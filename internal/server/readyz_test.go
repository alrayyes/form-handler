// SPDX-License-Identifier: GPL-3.0-or-later

package server_test

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alrayyes/form-handler/internal/config"
	"github.com/alrayyes/form-handler/internal/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// smtpGreeter answers like a mail server that is up: a 220 banner, then 221
// to QUIT. It counts the connections it took, so a test can tell a cached
// answer from a fresh probe.
func smtpGreeter(t *testing.T) (addr string, conns *atomic.Int32) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	conns = &atomic.Int32{}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns.Add(1)
			go greet(c)
		}
	}()

	return ln.Addr().String(), conns
}

// greet is one conversation: banner, then an OK for anything until QUIT.
func greet(c net.Conn) {
	defer func() { _ = c.Close() }()

	_, _ = c.Write([]byte("220 test ESMTP\r\n"))
	r := bufio.NewReader(c)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		if strings.HasPrefix(line, "QUIT") {
			_, _ = c.Write([]byte("221 bye\r\n"))

			return
		}
		_, _ = c.Write([]byte("250 ok\r\n"))
	}
}

// silentListener accepts and never says a word, which is a mail server that is
// reachable and hung.
func silentListener(t *testing.T) string {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { _ = c.Close() })
		}
	}()

	return ln.Addr().String()
}

func serviceOn(t *testing.T, smtpAddr string) *server.Service {
	t.Helper()

	svc, err := server.Build(config.Config{
		Forms: []config.Form{{
			ID:               config.DefaultFormID,
			Origins:          []string{"https://www.example.com"},
			From:             "site@example.com",
			To:               "info@example.com",
			RateLimitPerHour: 100,
			SMTP:             &config.SMTP{Addr: smtpAddr, Timeout: time.Second},
		}},
	}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)

	return svc
}

func TestReadyzIsOKWhenTheMailServerAnswers(t *testing.T) {
	t.Parallel()

	addr, _ := smtpGreeter(t)

	res := get(t, serviceOn(t, addr).Handler(), "/readyz")

	assert.Equal(t, http.StatusOK, res.Code)
	assert.JSONEq(t, `{"status":"ready"}`, res.Body.String())
}

func TestReadyzIs503WhenTheMailServerIsDown(t *testing.T) {
	t.Parallel()

	res := get(t, serviceOn(t, "127.0.0.1:1").Handler(), "/readyz")

	assert.Equal(t, http.StatusServiceUnavailable, res.Code)
	assert.JSONEq(t, `{"status":"unavailable"}`, res.Body.String())
}

func TestReadyzGivesUpOnAHungMailServerBeforeAHealthCheckWould(t *testing.T) {
	t.Parallel()

	h := serviceOn(t, silentListener(t)).Handler()

	start := time.Now()
	res := get(t, h, "/readyz")

	assert.Equal(t, http.StatusServiceUnavailable, res.Code)
	// The README's healthcheck gives a probe five seconds; answering inside
	// three leaves it room to hear the 503.
	assert.Less(t, time.Since(start), 3*time.Second)
}

func TestReadyzRemembersAnAnswerForAFewSeconds(t *testing.T) {
	t.Parallel()

	addr, conns := smtpGreeter(t)
	h := serviceOn(t, addr).Handler()

	for range 5 {
		require.Equal(t, http.StatusOK, get(t, h, "/readyz").Code)
	}

	assert.EqualValues(t, 1, conns.Load(), "every probe reached the mail server")
}

func TestReadyzTurns503OnDrainWhileTheServiceKeepsAnswering(t *testing.T) {
	t.Parallel()

	addr, _ := smtpGreeter(t)
	svc := serviceOn(t, addr)
	require.Equal(t, http.StatusOK, get(t, svc.Handler(), "/readyz").Code)

	svc.Drain()

	assert.Equal(t, http.StatusServiceUnavailable, get(t, svc.Handler(), "/readyz").Code)
	assert.Equal(t, http.StatusOK, get(t, svc.Handler(), "/healthz").Code,
		"draining is not dying: the process still answers")
}

// A load balancer that aborts its own probe must not make a healthy mail
// server look down to the next caller.
func TestAProbeThatHangsUpDoesNotPoisonTheNextAnswer(t *testing.T) {
	t.Parallel()

	addr, _ := smtpGreeter(t)
	h := serviceOn(t, addr).Handler()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/readyz", nil)
	h.ServeHTTP(httptest.NewRecorder(), req)

	assert.Equal(t, http.StatusOK, get(t, h, "/readyz").Code)
}

func TestHealthzStaysUpWhileTheMailServerIsDown(t *testing.T) {
	t.Parallel()

	res := get(t, serviceOn(t, "127.0.0.1:1").Handler(), "/healthz")

	assert.Equal(t, http.StatusOK, res.Code)
}

func TestReadyzIsQuietInTheAccessLog(t *testing.T) {
	t.Parallel()

	h, entries := serve(t, slog.LevelInfo)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	h.ServeHTTP(httptest.NewRecorder(), req)

	assert.Empty(t, entries(), "an orchestrator polls this every few seconds")
}

// The point of the delay: for that long the process still answers, and /readyz
// already says 503, so whatever routes traffic has time to stop.
func TestStopKeepsServingWhileReadyzSaysNo(t *testing.T) {
	t.Parallel()

	addr, _ := smtpGreeter(t)
	svc := serviceOn(t, addr)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := &http.Server{Handler: svc.Handler(), ReadHeaderTimeout: time.Second}
	go func() { _ = srv.Serve(ln) }()

	base := "http://" + ln.Addr().String()
	// Zero when the call fails, so it is safe inside Eventually's goroutine.
	status := func(path string) int {
		res, err := http.Get(base + path) //nolint:noctx // a loopback call in a test
		if err != nil {
			return 0
		}
		defer func() { _ = res.Body.Close() }()

		return res.StatusCode
	}
	require.Equal(t, http.StatusOK, status("/readyz"))

	stopped := make(chan error, 1)
	go func() { stopped <- svc.Stop(srv, 2*time.Second, time.Second) }()

	require.Eventually(t, func() bool { return status("/readyz") == http.StatusServiceUnavailable },
		time.Second, 10*time.Millisecond, "readiness never turned")
	assert.Equal(t, http.StatusOK, status("/healthz"), "the listener closed during the drain")

	select {
	case err := <-stopped:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("Stop never returned")
	}

	_, err = http.Get(base + "/healthz") //nolint:noctx,bodyclose // expected to fail
	assert.Error(t, err, "the listener is still open after Stop")
}

func TestStopWithNoDelayClosesAtOnce(t *testing.T) {
	t.Parallel()

	addr, _ := smtpGreeter(t)
	svc := serviceOn(t, addr)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := &http.Server{Handler: svc.Handler(), ReadHeaderTimeout: time.Second}
	go func() { _ = srv.Serve(ln) }()

	start := time.Now()

	require.NoError(t, svc.Stop(srv, 0, time.Second))
	assert.Less(t, time.Since(start), 500*time.Millisecond)
}

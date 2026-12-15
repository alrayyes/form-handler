// SPDX-License-Identifier: GPL-3.0-or-later

package server_test

import (
	"bufio"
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
	// A compose healthcheck gives a probe ten seconds by default; answering
	// inside three leaves it room to hear the 503.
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

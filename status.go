package discord

import (
	"context"
	"net/http"
	"path/filepath"

	"github.com/teslashibe/discord-go/internal/transport"
)

// GetMe verifies the session is live and returns the authenticated user. It
// is the liveness entry point for hosts: it lazily Connects when the client
// isn't connected yet, then re-probes /users/@me. A host credential prober
// (which adapts a GetMe(ctx) (..., error) method into a health check) uses
// this to report connected/expired rather than mere credential presence.
func (c *Client) GetMe(ctx context.Context) (*User, error) {
	c.mu.RLock()
	closed := c.closed
	connected := c.connected
	c.mu.RUnlock()
	if closed {
		return nil, ErrClosed
	}
	if !connected {
		if err := c.Connect(ctx); err != nil {
			return nil, err
		}
	}
	var u User
	if err := c.withDoer(func(d *transport.Doer) error {
		return d.JSON(ctx, http.MethodGet, "/api/v9/users/@me", nil, &u, nil)
	}); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.selfUser = &u
	c.mu.Unlock()
	return &u, nil
}

// Status returns a snapshot of the client's auth/connection state.
// Returns (StatusReport{...}, nil) even when not authorised — callers
// inspect the booleans to decide what to do.
func (c *Client) Status(ctx context.Context) (StatusReport, error) {
	rep := StatusReport{StoreDir: c.storeDir}
	if !filepath.IsAbs(rep.StoreDir) {
		if abs, err := filepath.Abs(rep.StoreDir); err == nil {
			rep.StoreDir = abs
		}
	}
	c.mu.RLock()
	rep.Connected = c.connected
	self := c.selfUser
	c.mu.RUnlock()

	if self != nil {
		rep.Authorized = true
		rep.SelfID = self.ID
		rep.SelfUsername = self.Username
		rep.SelfGlobalName = self.GlobalName
	}
	rep.StoredMessages = c.storedMessageCount(ctx)

	if !rep.Connected {
		rep.HelpAuth = "set Config.Token (extract from web client devtools, see README) and call Connect"
		return rep, nil
	}
	if !rep.Authorized {
		// Re-probe — Connect's first call may have been transient.
		_ = c.withDoer(func(d *transport.Doer) error {
			var u User
			if err := d.JSON(ctx, http.MethodGet, "/api/v9/users/@me", nil, &u, nil); err == nil {
				c.mu.Lock()
				c.selfUser = &u
				c.mu.Unlock()
				rep.Authorized = true
				rep.SelfID = u.ID
				rep.SelfUsername = u.Username
				rep.SelfGlobalName = u.GlobalName
			}
			return nil
		})
	}
	return rep, nil
}

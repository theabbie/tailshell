package tailx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"tailscale.com/tsnet"
)

// Browser sign-in: a node with no auth key gets a login URL from Tailscale. The
// user opens it, signs in with their own account and the node joins their own
// tailnet. The node's keys are only saved once the sign-in is done, so the same
// running node has to be asked again afterwards: it is kept in this instance's
// memory between the two requests. If another instance answers the second one,
// the session is gone and the user starts again.

var ErrNoLogin = errors.New("this sign-in session is gone (it expired or another server instance answered); start again")

type pending struct {
	srv *tsnet.Server
	dir string
	url string
}

var (
	pmu  sync.Mutex
	pend = map[string]*pending{}
)

const loginKeep = 8 * time.Minute

func tempDir(prefix string) (string, error) {
	rnd := make([]byte, 6)
	rand.Read(rnd)
	dir := filepath.Join(os.TempDir(), prefix+hex.EncodeToString(rnd))
	return dir, os.MkdirAll(dir, 0o700)
}

func drop(id string, closeNode bool) {
	pmu.Lock()
	p := pend[id]
	delete(pend, id)
	pmu.Unlock()
	if p != nil && closeNode {
		p.srv.Close()
		os.RemoveAll(p.dir)
	}
}

// BeginLogin starts a node without a key and returns an id for it with the
// sign-in URL. The node keeps running for a few minutes.
func BeginLogin(ctx context.Context) (id, url string, err error) {
	dir, err := tempDir("ts-login-")
	if err != nil {
		return "", "", err
	}
	srv := newServer(dir, "")
	fail := func(err error) (string, string, error) { srv.Close(); os.RemoveAll(dir); return "", "", err }
	if err := srv.Start(); err != nil {
		return fail(err)
	}
	lc, err := srv.LocalClient()
	if err != nil {
		return fail(err)
	}
	deadline := time.Now().Add(25 * time.Second)
	for url == "" && time.Now().Before(deadline) && ctx.Err() == nil {
		if st, err := lc.StatusWithoutPeers(ctx); err == nil {
			url = st.AuthURL
		}
		if url == "" {
			time.Sleep(300 * time.Millisecond)
		}
	}
	if url == "" {
		return fail(errors.New("Tailscale did not return a sign-in link; try again"))
	}
	b := make([]byte, 12)
	rand.Read(b)
	id = hex.EncodeToString(b)
	pmu.Lock()
	pend[id] = &pending{srv: srv, dir: dir, url: url}
	pmu.Unlock()
	time.AfterFunc(loginKeep, func() { drop(id, true) })
	return id, url, nil
}

// FinishLogin waits a few seconds for the sign-in to complete. When it has, it
// returns the node state; otherwise done is false and url is the current link.
func FinishLogin(ctx context.Context, id string) (state []byte, url string, done bool, err error) {
	pmu.Lock()
	p := pend[id]
	pmu.Unlock()
	if p == nil {
		return nil, "", false, ErrNoLogin
	}
	lc, err := p.srv.LocalClient()
	if err != nil {
		return nil, "", false, err
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		if st, err := lc.StatusWithoutPeers(ctx); err == nil {
			if st.BackendState == "Running" {
				drop(id, false)
				state, err := adopt(ctx, p.srv, p.dir)
				return state, "", err == nil, err
			}
			if st.AuthURL != "" {
				url = st.AuthURL
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return nil, url, false, nil
}

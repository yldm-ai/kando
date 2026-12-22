package main

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"kando/apps/kando/kandocloud"
	"kando/apps/kando/settings"

	ns "github.com/nsgo-dev/nsgo/core"
)

// 看懂账号 (Settings › 会员): the Kando account, signed in to Kando Cloud, Kando's own backend, with Google in the browser (package kandocloud). Kando Plus is the account's (state_plus.go), and so are Kando Hosted and the AI allowance as Kando Cloud gets them; no other product's account is involved.
//
// The refresh token is kept in the system's secure store, in the partition kandoPartition, never in settings.json, which says only that Kando is signed in and as whom (savedKandoAccount). Where the system has no secure store, as a Linux session without a Secret Service, it is kept in settings.json instead, and the log says so. The access token, good for 15 minutes, lives in memory only. The refresh token is read once the window is ready (kandoLoad), off the engine's goroutine, as the system may ask the user first; until then the account makes every ask wait for it (kandoCred.wait).

// kandoPartition is the partition of the system's secure store the sign-in is kept in (ns.Scope.ProvideSecrets), and kandoAccountRefresh its account there.
const (
	kandoPartition      = "kandocloud"
	kandoAccountRefresh = "refresh"
)

// kandoSignInWait is how long a sign-in waits for the user in the browser.
const kandoSignInWait = 10 * time.Minute

// kandoLoadWait bounds how long an ask waits for the sign-in to be read from the secure store at startup, as the system may be asking the user to allow it.
const kandoLoadWait = 2 * time.Minute

// kandoVault is where the sign-in is kept: the secure store's partition (ns.Secrets), or the one a test sets (kandoAccount.vault).
type kandoVault interface {
	Get(account string) (string, bool, error)
	Set(account, value string) error
	Delete(account string) error
}

// kandoLogin is the browser sign-in (kandocloud.Login). Tests replace it.
var kandoLogin = kandocloud.Login

// errKandoNotOpened is the browser not opening Kando Cloud's sign-in page.
var errKandoNotOpened = errors.New("no app opened the sign-in page")

// errKandoMissing is the sign-in settings.json says Kando holds not being where it is kept.
var errKandoMissing = errors.New("the Kando account's sign-in is not in the secure store")

// kandoAccount is the state of the Kando account.
type kandoAccount struct {
	// cfg is where Kando Cloud is: its own API, or the one KANDO_CLOUD_URL names, or a test's.
	cfg kandocloud.Config
	// signedIn is what settings.json says: Kando holds a Kando account, name and email as Kando Cloud last said them. plain is set where the refresh token is kept in settings.json, as fallback, for want of a secure store.
	signedIn    bool
	name, email string
	plain       bool
	fallback    string
	// cred is the sign-in Kando holds, nil when it holds none. loaded is set once its refresh token was read (kandoLoad); missing when it was not found where settings.json says it is.
	cred    *kandoCred
	loaded  bool
	missing bool
	// signingIn is a sign-in under way, which cancelSignIn stops; signInGen numbers the sign-ins, so the answer of one that was stopped is dropped, and attempts says which may keep its tokens, from its own goroutine. problem is why the last sign-in failed, or why the sign-in ended, nil when nothing went wrong.
	signingIn    bool
	cancelSignIn context.CancelFunc
	signInGen    int
	attempts     *kandoAttempts
	problem      error
	// notSaved is set while the last renewal of the sign-in could not be kept (kandocloud.SessionHooks.PersistFailed).
	notSaved bool
	// meGen numbers the asks of who the account is; shown is Settings › 会员 showing at the last afterChange, so opening it asks once.
	meGen int
	shown bool
	// meFor is the sign-in the last ask of who the account is ended for, whether it worked or not, and created when that account was made, zero when that is not known.
	meFor   *kandoCred
	created time.Time
	// vault, when set, is the store a test keeps the sign-in in.
	vault func() kandoVault
}

func newKandoAccount() kandoAccount {
	return kandoAccount{cfg: kandocloud.ConfigFromEnv(), loaded: true, attempts: &kandoAttempts{}}
}

// kandoAttempts is the sign-in attempt that is current (kandoAccount.signInGen), as the attempts' goroutines read it, and the lock their writes to the secure store take, so an attempt that is no longer current never writes its refresh token over the one of the attempt after it.
type kandoAttempts struct {
	mu      sync.Mutex
	current atomic.Int64
}

// errKandoStale is the tokens of a sign-in attempt that is no longer the current one, which are not kept.
var errKandoStale = errors.New("a later sign-in took the place of this one")

// savedKandoAccount is the Kando account's part of settings.json: whether Kando is signed in, and the account's name and email as the page shows them. The refresh token is only here where the system has no secure store (KandoFallbackRefresh).
type savedKandoAccount struct {
	KandoSignedIn        bool   `json:"kandoSignedIn,omitempty"`
	KandoName            string `json:"kandoName,omitempty"`
	KandoEmail           string `json:"kandoEmail,omitempty"`
	KandoFallbackRefresh string `json:"kandoFallbackRefresh,omitempty"`
}

// clean keeps a name, an email and a refresh token only while signed in.
func (s *savedKandoAccount) clean() {
	s.KandoName, s.KandoEmail, s.KandoFallbackRefresh = strings.TrimSpace(s.KandoName), strings.TrimSpace(s.KandoEmail), strings.TrimSpace(s.KandoFallbackRefresh)
	if !s.KandoSignedIn {
		s.KandoName, s.KandoEmail, s.KandoFallbackRefresh = "", "", ""
	}
}

// kandoAccountHooks: the sign-in is taken back at startup from settings.json alone, and its refresh token read from the secure store once the window is ready. Opening Settings › 会员 asks Kando Cloud who the account is, so a name changed elsewhere shows.
func (a *app) kandoAccountHooks() areaHooks {
	return areaHooks{
		save: func(saved *savedSettings) {
			k := &a.kando
			s := savedKandoAccount{KandoSignedIn: k.signedIn, KandoName: k.name, KandoEmail: k.email}
			if k.signedIn && k.plain {
				s.KandoFallbackRefresh = k.fallback
			}
			saved.savedKandoAccount = s
		},
		restore:     a.kandoRestore,
		ready:       a.kandoLoad,
		afterChange: a.kandoFollowPage,
	}
}

// kandoRestore takes back from settings.json whether Kando is signed in, without reading the secure store, which only exists once the app runs: signed in, the account waits until kandoLoad read it.
func (a *app) kandoRestore(saved savedSettings) {
	k := &a.kando
	k.signedIn, k.name, k.email = saved.KandoSignedIn, saved.KandoName, saved.KandoEmail
	k.plain, k.fallback = saved.KandoFallbackRefresh != "", saved.KandoFallbackRefresh
	if k.signedIn {
		k.cred, k.loaded = newKandoCred(), false
	}
}

// kandoCred is one sign-in as the asks use it, from any goroutine: loaded closes once session is set, or missing says why there is none.
type kandoCred struct {
	loaded  chan struct{}
	session *kandocloud.Session
	missing error
	// plain is set where the refresh token is kept in settings.json, for want of a secure store.
	plain atomic.Bool
}

func newKandoCred() *kandoCred { return &kandoCred{loaded: make(chan struct{})} }

// ready makes the sign-in usable with session, or without one, missing saying why. Call it once.
func (c *kandoCred) ready(session *kandocloud.Session, missing error) {
	c.session, c.missing = session, missing
	close(c.loaded)
}

// readySession is c once read, with a session; nil before or without one.
func (c *kandoCred) readySession() *kandocloud.Session {
	if c == nil {
		return nil
	}
	select {
	case <-c.loaded:
		return c.session
	default:
		return nil
	}
}

// wait is the session once the sign-in is read, or why there is none: missing, or the read taking longer than kandoLoadWait, or ctx ending.
func (c *kandoCred) wait(ctx context.Context) (*kandocloud.Session, error) {
	limit := time.NewTimer(kandoLoadWait)
	defer limit.Stop()
	select {
	case <-c.loaded:
	case <-limit.C:
		return nil, errKandoMissing
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if c.session == nil {
		return nil, c.missing
	}
	return c.session, nil
}

// kandoStore is where the sign-in is kept: the secure store's partition kandoPartition, or a test's. Without the app's scope, one that fails with ns.ErrSecretsUnavailable.
func (a *app) kandoStore() kandoVault {
	if a.kando.vault != nil {
		return a.kando.vault()
	}
	if a.cx == nil {
		return ns.Secrets{}
	}
	inner := a.cx.Child()
	var secrets ns.Secrets
	inner.Run(func() {
		inner.ProvideSecrets(kandoPartition)
		secrets = inner.Secrets()
	})
	inner.Dispose()
	return secrets
}

// kandoKeep keeps the refresh token of a sign-in before it is used: in vault, or, where the system has no secure store, in settings.json (plain), which the log says. It runs off the engine's goroutine.
func kandoKeep(vault kandoVault, refresh string) (plain bool, err error) {
	err = vault.Set(kandoAccountRefresh, refresh)
	if errors.Is(err, ns.ErrSecretsUnavailable) {
		log.Printf("kandocloud: no secure store, so the sign-in is kept in settings.json")
		return true, nil
	}
	return false, err
}

// kandoSessionHooks is what the session of cred tells the app: a renewal's refresh token is kept where the sign-in is kept, in vault or, without a secure store, in settings.json through the engine's goroutine, before its access token is handed out; a sign-in Kando Cloud ended signs Kando out and says so; a renewal that could not be kept is said on the page.
func (a *app) kandoSessionHooks(cred *kandoCred, vault kandoVault) kandocloud.SessionHooks {
	k, update := &a.kando, a.update
	return kandocloud.SessionHooks{
		Persist: func(t kandocloud.Tokens) error {
			if !cred.plain.Load() {
				err := vault.Set(kandoAccountRefresh, t.Refresh)
				if !errors.Is(err, ns.ErrSecretsUnavailable) {
					return err
				}
				log.Printf("kandocloud: no secure store, so the renewed sign-in is kept in settings.json")
				cred.plain.Store(true)
			}
			saved := make(chan error, 1)
			update(func() {
				if k.cred != cred {
					saved <- nil
					return
				}
				k.plain, k.fallback = true, t.Refresh
				saved <- a.saveSettings()
			})
			select {
			case err := <-saved:
				return err
			case <-time.After(10 * time.Second):
				return errors.New("settings.json was not saved in time")
			}
		},
		Ended: func(err error) {
			log.Printf("kandocloud: Kando Cloud no longer takes the sign-in: %v", err)
			update(func() {
				if k.cred == cred {
					a.kandoSignOutWith(kandocloud.ErrSignedOut, false)
				}
			})
		},
		PersistFailed: func(err error) {
			if err != nil {
				log.Printf("kandocloud: keeping the renewed sign-in failed: %v", err)
			}
			update(func() {
				if k.cred == cred {
					k.notSaved = err != nil
				}
			})
		},
	}
}

// kandoLoad reads the sign-in settings.json says Kando holds from the secure store, off the engine's goroutine, and makes it usable; asks made meanwhile waited for it. Where it is not found, Kando stays signed in with a sign-in that says it is missing, so the page says to sign in again.
func (a *app) kandoLoad() {
	k := &a.kando
	cred := k.cred
	if !k.signedIn || cred == nil || k.loaded {
		k.loaded = true
		return
	}
	vault := a.kandoStore()
	cfg, plain, fallback, update := k.cfg, k.plain, k.fallback, a.update
	hooks := a.kandoSessionHooks(cred, vault)
	go func() {
		refresh, err := fallback, error(nil)
		if !plain {
			refresh, _, err = vault.Get(kandoAccountRefresh)
		}
		var missing error
		switch {
		case err != nil:
			log.Printf("kandocloud: reading the sign-in from the secure store failed: %v", err)
			missing = errKandoMissing
		case refresh == "":
			log.Printf("kandocloud: settings.json says Kando is signed in, but the sign-in is not in the secure store")
			missing = errKandoMissing
		}
		var session *kandocloud.Session
		if missing == nil {
			cred.plain.Store(plain)
			session = kandocloud.NewSession(cfg, kandocloud.Tokens{Refresh: refresh}, hooks)
		}
		cred.ready(session, missing)
		update(func() {
			if k.cred == cred {
				k.loaded, k.missing = true, missing != nil
			}
		})
	}()
}

// kandoSignIn signs in in the browser, in place of any sign-in under way; offline mode, which reaches no service, refuses at once. The refresh token it gets is kept before the account is used, and only while it is still the current attempt.
func (a *app) kandoSignIn() {
	k := &a.kando
	if a.privacy.offline || a.cx == nil {
		return
	}
	if k.cancelSignIn != nil {
		k.cancelSignIn()
	}
	k.signInGen++
	gen := k.signInGen
	k.attempts.current.Store(int64(gen))
	attempts := k.attempts
	ctx, cancel := context.WithTimeout(a.privacyContext(), kandoSignInWait)
	k.signingIn, k.cancelSignIn, k.problem = true, cancel, nil
	cfg, update, language, vault := k.cfg, a.update, a.prefs.interfaceLanguage, a.kandoStore()
	open := a.kandoOpener(ctx)
	go func() {
		tokens, err := kandoLogin(ctx, cfg, kandocloud.Browser{Open: open, Language: language})
		plain := false
		if err == nil {
			attempts.mu.Lock()
			if attempts.current.Load() != int64(gen) {
				err = errKandoStale
			} else {
				plain, err = kandoKeep(vault, tokens.Refresh)
			}
			attempts.mu.Unlock()
		}
		update(func() { a.kandoSignedIn(gen, tokens, plain, err) })
	}()
}

// kandoOpener opens a page in the browser from the sign-in's goroutine, through the engine's (openExternal), and says whether it opened.
func (a *app) kandoOpener(ctx context.Context) func(string) error {
	update, cx := a.update, a.cx
	return func(link string) error {
		opened := make(chan bool, 1)
		update(func() { cx.Run(func() { openExternal(cx, link, func(ok bool) { opened <- ok }) }) })
		select {
		case ok := <-opened:
			if !ok {
				return errKandoNotOpened
			}
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// kandoCancelSignIn stops the sign-in under way.
func (a *app) kandoCancelSignIn() {
	k := &a.kando
	k.signInGen++
	k.attempts.current.Store(int64(k.signInGen))
	if k.cancelSignIn != nil {
		k.cancelSignIn()
	}
	k.signingIn, k.cancelSignIn = false, nil
}

// kandoSignedIn takes the answer of the sign-in gen: signed in, the account is used from now on, settings.json says so, and Kando Cloud is asked who it is; Kando Plus follows the account by itself (plusFollow). A sign-in stopped meanwhile that got tokens anyway gives them back to Kando Cloud.
func (a *app) kandoSignedIn(gen int, tokens kandocloud.Tokens, plain bool, err error) {
	k := &a.kando
	if gen != k.signInGen || errors.Is(err, errKandoStale) {
		if err == nil || errors.Is(err, errKandoStale) {
			a.kandoRevoke(tokens.Refresh)
		}
		return
	}
	k.signingIn, k.cancelSignIn = false, nil
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			log.Printf("kandocloud: signing in failed: %v", err)
			k.problem = err
		}
		return
	}
	if s := k.cred.readySession(); s != nil {
		// Signed in again over a sign-in still held: the old one is given back.
		a.kandoRevoke(s.End().Refresh)
	}
	cred := newKandoCred()
	cred.plain.Store(plain)
	k.cred, k.signedIn, k.loaded, k.missing = cred, true, true, false
	k.plain, k.fallback = plain, ""
	if plain {
		k.fallback = tokens.Refresh
	}
	k.problem, k.notSaved, k.name, k.email = nil, false, "", ""
	cred.ready(kandocloud.NewSession(k.cfg, tokens, a.kandoSessionHooks(cred, a.kandoStore())), nil)
	if err := a.saveSettings(); err != nil {
		a.saveErr = a.messages().SettingsAISaveFailed(err.Error())
	}
	a.kandoFetchMe()
}

// kandoSignOut signs Kando out of its account: the account goes at once, and off the engine's goroutine the sign-in is deleted from where it is kept and Kando Cloud revokes it, except in offline mode, which sends nothing.
func (a *app) kandoSignOut() { a.kandoSignOutWith(nil, true) }

// kandoSignOutWith signs out, problem being why the page then says, nil when the user signed out; revoke has Kando Cloud revoke the sign-in, which one it ended itself needs not.
func (a *app) kandoSignOutWith(problem error, revoke bool) {
	k := &a.kando
	a.kandoCancelSignIn()
	cred := k.cred
	k.cred, k.signedIn, k.loaded, k.missing, k.name, k.email = nil, false, true, false, "", ""
	k.plain, k.fallback, k.notSaved, k.problem = false, "", false, problem
	k.meGen++
	if err := a.saveSettings(); err != nil {
		a.saveErr = a.messages().SettingsAISaveFailed(err.Error())
	}
	vault, cfg, offline := a.kandoStore(), k.cfg, a.privacy.offline
	go func() {
		refresh := ""
		if cred != nil {
			select {
			case <-cred.loaded:
				if cred.session != nil {
					refresh = cred.session.End().Refresh
				}
			case <-time.After(30 * time.Second):
			}
		}
		if err := vault.Delete(kandoAccountRefresh); err != nil && !errors.Is(err, ns.ErrSecretsUnavailable) {
			log.Printf("kandocloud: deleting the sign-in from the secure store failed: %v", err)
		}
		if !revoke || refresh == "" {
			return
		}
		if offline {
			log.Printf("kandocloud: offline mode is on, so the sign-in was not revoked at Kando Cloud")
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := kandocloud.Logout(ctx, cfg, refresh); err != nil {
			log.Printf("kandocloud: revoking the sign-in failed: %v", err)
		}
	}()
}

// kandoRevoke has Kando Cloud revoke refresh off the engine's goroutine; offline mode sends nothing.
func (a *app) kandoRevoke(refresh string) {
	if refresh == "" || a.privacy.offline {
		return
	}
	cfg := a.kando.cfg
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := kandocloud.Logout(ctx, cfg, refresh); err != nil {
			log.Printf("kandocloud: revoking a sign-in no longer used failed: %v", err)
		}
	}()
}

// kandoFollowPage asks who the account is as Settings › 会员 opens, once each time it does. It reports whether that changed what the page reads, which it does not until the answer lands.
func (a *app) kandoFollowPage() bool {
	k := &a.kando
	open := a.prefs.open && a.SettingsSection() == settings.SectionPlus
	if open == k.shown {
		return false
	}
	k.shown = open
	if open {
		a.kandoFetchMe()
	}
	return false
}

// kandoFetchMe asks Kando Cloud who the account is, off the engine's goroutine, and keeps its name and email, which settings.json keeps for the next start; nothing while Kando is not signed in or offline mode is on. A failure keeps what was known.
func (a *app) kandoFetchMe() {
	k := &a.kando
	cred := k.cred
	if cred == nil || k.missing || a.privacy.offline {
		return
	}
	k.meGen++
	gen, update, net := k.meGen, a.update, a.privacyContext()
	go func() {
		ctx, cancel := context.WithTimeout(net, 20*time.Second)
		defer cancel()
		session, err := cred.wait(ctx)
		var me kandocloud.Me
		if err == nil {
			me, err = kandocloud.FetchMe(ctx, session)
		}
		update(func() {
			if gen != k.meGen || k.cred != cred {
				return
			}
			k.meFor, k.created = cred, me.CreatedAt
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					log.Printf("kandocloud: asking who the account is failed: %v", err)
				}
				return
			}
			if me.Name != k.name || me.Email != k.email {
				k.name, k.email = me.Name, me.Email
				if err := a.saveSettings(); err != nil {
					a.saveErr = a.messages().SettingsAISaveFailed(err.Error())
				}
			}
		})
	}()
}

// kandoAccountState is the account as Settings › 会员 shows it (settings.KandoAccount). UI thread only.
func (a *app) kandoAccountState() settings.KandoAccount {
	k := &a.kando
	acc := settings.KandoAccount{
		Offline:   a.privacy.offline,
		Loading:   k.signedIn && !k.loaded,
		SignedIn:  k.signedIn && k.loaded && !k.missing,
		SigningIn: k.signingIn,
		Name:      k.name,
		Email:     k.email,
		NotSaved:  k.notSaved,
	}
	switch {
	case k.missing:
		acc.Problem = settings.KandoMissing
	case k.problem == nil:
	case errors.Is(k.problem, errKandoNotOpened):
		acc.Problem = settings.KandoBrowserClosed
	case errors.Is(k.problem, kandocloud.ErrDenied):
		acc.Problem = settings.KandoDenied
	case errors.Is(k.problem, kandocloud.ErrSignedOut):
		acc.Problem = settings.KandoEnded
	case errors.Is(k.problem, context.DeadlineExceeded):
		acc.Problem = settings.KandoTimedOut
	default:
		acc.Problem = settings.KandoFailed
	}
	return acc
}

// kandoSecrets are the sign-in's tokens the app holds, which a feedback issue must not carry (feedbackSecrets): the session's, and the refresh token settings.json keeps without a secure store.
func (k *kandoAccount) kandoSecrets() []string {
	out := []string{k.fallback}
	if s := k.cred.readySession(); s != nil {
		t := s.Tokens()
		out = append(out, t.Access, t.Refresh)
	}
	return out
}

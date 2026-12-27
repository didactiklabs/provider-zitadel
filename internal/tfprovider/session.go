package tfprovider

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/pkg/errors"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/helper"
	"github.com/zitadel/zitadel-go/v3/pkg/client/zitadel"
	"golang.org/x/oauth2"
	"golang.org/x/sync/singleflight"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/status"
)

const (
	// connectTimeout bounds the OIDC discovery that is part of opening a session.
	connectTimeout = 30 * time.Second
	// httpTimeout bounds every OIDC discovery and token request. The token
	// source has no context of its own, so without it an unresponsive server
	// would block a reconcile worker forever.
	httpTimeout = 30 * time.Second
	// callTimeout bounds a single API call.
	callTimeout = 60 * time.Second
	// idleTimeout is how long a session that nobody uses is kept, which is what
	// happens to the previous session after a secret rotation.
	idleTimeout = time.Hour
	// closeDelay lets the calls in flight end before a dropped session is
	// closed. It has to exceed the reconcile timeout (3 minutes).
	closeDelay = 5 * time.Minute
)

// Credentials are the contents of the secret a ProviderConfig refers to. The
// keys are those of the Terraform provider's configuration.
type Credentials struct {
	Domain   string
	Port     string
	Insecure bool

	// AccessToken is a personal access token.
	AccessToken string
	// Token is the deprecated name of JWTProfileFile.
	Token string
	// JWTFile is the path of a file that contains a presigned JWT.
	JWTFile string
	// JWTProfileFile is the path of a machine key file.
	JWTProfileFile string
	// JWTProfileJSON is a machine key.
	JWTProfileJSON string
}

// ParseCredentials reads the credentials from the JSON document in the secret.
// Its errors never contain a value of the document.
func ParseCredentials(data []byte) (Credentials, error) { //nolint:gocyclo // A flat list of cases.
	raw := map[string]any{}
	if err := json.Unmarshal(data, &raw); err != nil {
		// The syntax errors of encoding/json may quote a character of the input.
		return Credentials{}, errors.New("the credentials are not a JSON object")
	}
	values := map[string]string{}
	for k, v := range raw {
		switch v := v.(type) {
		case string:
			values[k] = v
		case bool:
			values[k] = strconv.FormatBool(v)
		case float64:
			values[k] = strconv.FormatFloat(v, 'f', -1, 64)
		case nil:
		default:
			return Credentials{}, errors.Errorf("the value of %q in the credentials has to be a string", k)
		}
	}
	c := Credentials{
		Domain:         values[helper.DomainVar],
		Port:           values[helper.PortVar],
		AccessToken:    values[helper.AccessTokenVar],
		Token:          values[helper.TokenVar],
		JWTFile:        values[helper.JWTFileVar],
		JWTProfileFile: values[helper.JWTProfileFileVar],
		JWTProfileJSON: values[helper.JWTProfileJSONVar],
	}
	if v := values[helper.InsecureVar]; v != "" {
		insecure, err := strconv.ParseBool(v)
		if err != nil {
			return Credentials{}, errors.Errorf("the value of %q in the credentials has to be true or false", helper.InsecureVar)
		}
		c.Insecure = insecure
	}
	if c.Domain == "" {
		return Credentials{}, errors.Errorf("%q is missing in the credentials", helper.DomainVar)
	}
	return c.withOneMethod()
}

// withOneMethod keeps only the authentication method that takes effect if more
// than one is set. The order is that of helper.GetClientInfo, which previous
// versions of this provider relied on.
func (c Credentials) withOneMethod() (Credentials, error) {
	selected := false
	for _, v := range []*string{&c.AccessToken, &c.Token, &c.JWTFile, &c.JWTProfileFile, &c.JWTProfileJSON} {
		if selected {
			*v = ""
		}
		selected = selected || *v != ""
	}
	if !selected {
		return Credentials{}, errors.Errorf("one of %q, %q, %q, %q and %q has to be set in the credentials",
			helper.JWTProfileJSONVar, helper.AccessTokenVar, helper.JWTProfileFileVar, helper.JWTFileVar, helper.TokenVar)
	}
	return c, nil
}

type cacheKey [sha256.Size]byte

// key identifies the content of the credentials. That includes the content of
// the file they refer to, so that a rotation of a mounted secret is noticed.
func (c Credentials) key() (cacheKey, error) {
	var file []byte
	if path := c.Token + c.JWTFile + c.JWTProfileFile; path != "" { // At most one is set.
		var err error
		if file, err = os.ReadFile(path); err != nil { //nolint:gosec // The path is part of the provider's configuration.
			return cacheKey{}, errors.Wrap(err, "cannot read the credentials file")
		}
	}
	// The quotes keep the values apart, so that different credentials never have
	// the same input.
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%q %q %t %q %q %q %q %q %q", c.Domain, c.Port, c.Insecure,
		c.AccessToken, c.Token, c.JWTFile, c.JWTProfileFile, c.JWTProfileJSON, file)
	return cacheKey(h.Sum(nil)), nil
}

// A Session is an authenticated connection to a Zitadel instance. It holds one
// access token and renews it when it expires.
type Session struct {
	conn sessionConn
	// drop removes the session from the cache it is in.
	drop func()
}

type sessionConn interface {
	grpc.ClientConnInterface
	Close() error
}

func (s *Session) invoke(ctx context.Context, method string, req, reply any, opts ...grpc.CallOption) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	err := s.conn.Invoke(ctx, method, req, reply, opts...)
	// The server does not accept the token (any more), although it has not
	// expired: log in anew with the next reconcile instead of using it on.
	if status.Code(err) == codes.Unauthenticated {
		s.drop()
	}
	return err
}

// Sessions caches the sessions by the content of their credentials.
type Sessions struct {
	open  func(ctx context.Context, c Credentials) (sessionConn, error)
	now   func() time.Time
	after func(d time.Duration, f func())

	flight singleflight.Group

	mu      sync.Mutex
	entries map[cacheKey]*entry
}

type entry struct {
	session  *Session
	lastUsed time.Time
}

// NewSessions returns an empty cache.
func NewSessions() *Sessions {
	return &Sessions{
		open:    openConn,
		now:     time.Now,
		after:   func(d time.Duration, f func()) { time.AfterFunc(d, f) },
		entries: map[cacheKey]*entry{},
	}
}

// Get returns the session for the credentials and opens it if there is none.
func (s *Sessions) Get(ctx context.Context, c Credentials) (*Session, error) {
	k, err := c.key()
	if err != nil {
		return nil, err
	}
	if session := s.lookup(k); session != nil {
		return session, nil
	}
	// All resources are reconciled at once when the provider starts. Only one
	// of them logs in, the others wait for it, each no longer than its context.
	ch := s.flight.DoChan(string(k[:]), func() (any, error) {
		if session := s.lookup(k); session != nil {
			return session, nil
		}
		// The session outlives the reconcile that happens to open it.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), connectTimeout)
		defer cancel()
		conn, err := s.open(ctx, c)
		if err != nil {
			return nil, err
		}
		return s.store(k, conn), nil
	})
	select {
	case <-ctx.Done():
		return nil, errors.Wrap(ctx.Err(), "cannot connect to Zitadel")
	case r := <-ch:
		if r.Err != nil {
			return nil, errors.Wrap(r.Err, "cannot connect to Zitadel")
		}
		return r.Val.(*Session), nil //nolint:forcetypeassert // Set right above.
	}
}

func (s *Sessions) lookup(k cacheKey) *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for other, e := range s.entries {
		if other != k && now.Sub(e.lastUsed) > idleTimeout {
			s.remove(other, e.session)
		}
	}
	e, ok := s.entries[k]
	if !ok {
		return nil
	}
	e.lastUsed = now
	return e.session
}

func (s *Sessions) store(k cacheKey, conn sessionConn) *Session {
	session := &Session{conn: conn}
	session.drop = func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.remove(k, session)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[k] = &entry{session: session, lastUsed: s.now()}
	return session
}

// remove expects the lock to be held. It does nothing if the session has
// already been removed or replaced.
func (s *Sessions) remove(k cacheKey, session *Session) {
	if e, ok := s.entries[k]; !ok || e.session != session {
		return
	}
	delete(s.entries, k)
	s.after(closeDelay, func() { _ = session.conn.Close() })
}

// openConn connects to Zitadel the way the Terraform provider does. The token
// source of the connection logs in with the first call.
func openConn(ctx context.Context, c Credentials) (sessionConn, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, &http.Client{Timeout: httpTimeout})
	info, err := helper.GetClientInfo(ctx, c.Insecure, c.Domain, c.AccessToken, c.Token, c.JWTFile, c.JWTProfileFile, c.JWTProfileJSON,
		"", "", "", "", "", "", c.Port, false, nil)
	if err != nil {
		return nil, err
	}
	options := append(info.Options, zitadel.WithDialOptions(grpc.WithKeepaliveParams(keepalive.ClientParameters{ //nolint:gocritic // info is not used again.
		// Notice a connection that a load balancer dropped silently.
		Time:    5 * time.Minute,
		Timeout: 20 * time.Second,
	})))
	conn, err := zitadel.NewConnection(ctx, info.Issuer, info.Domain, []string{oidc.ScopeOpenID, zitadel.ScopeZitadelAPI()}, options...)
	if err != nil {
		return nil, err
	}
	return conn, nil
}

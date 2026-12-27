package tfprovider

import (
	"context"
	"errors"
	"net"

	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/helper"
	"github.com/zitadel/zitadel-go/v3/pkg/client/zitadel"
	"golang.org/x/oauth2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The Terraform provider keeps one API client per service in package-level
// variables (see its helper/client.go): the credentials of the first caller are
// used by every later caller in the process. That is fine for Terraform, which
// starts one process per provider configuration. Used as a library it would
// send the calls of every ProviderConfig to the first Zitadel instance, and
// would never pick up a rotated secret.
//
// So these global clients are never given real credentials. They are built from
// routerClientInfo, whose only job is to hand each call over to the Session
// found in the context of the call. A call without a Session fails, it can
// never reach the wrong instance.

var errRouterOnly = errors.New("the shared Zitadel client only routes calls to a session and has no connection of its own")

type sessionKey struct{}

func withSession(ctx context.Context, s *Session) context.Context {
	return context.WithValue(ctx, sessionKey{}, s)
}

func sessionFrom(ctx context.Context) (*Session, error) {
	if s, ok := ctx.Value(sessionKey{}).(*Session); ok && s != nil {
		return s, nil
	}
	return nil, status.Error(codes.Internal, "no Zitadel session in the context of the API call")
}

func routeUnary(ctx context.Context, method string, req, reply any, _ *grpc.ClientConn, _ grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	s, err := sessionFrom(ctx)
	if err != nil {
		return err
	}
	return s.invoke(ctx, method, req, reply, opts...)
}

func routeStream(ctx context.Context, desc *grpc.StreamDesc, _ *grpc.ClientConn, method string, _ grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
	s, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	return s.conn.NewStream(ctx, desc, method, opts...)
}

type noToken struct{}

func (noToken) Token() (*oauth2.Token, error) { return nil, errRouterOnly }

// routerClientInfo is what the resources of the Terraform provider receive as
// their provider metadata. The interceptors never pass a call on to the
// connection, and its dialer refuses to connect.
func routerClientInfo() *helper.ClientInfo {
	return &helper.ClientInfo{
		Domain: "passthrough:///session-router.invalid",
		Issuer: "https://session-router.invalid",
		Options: []zitadel.Option{
			zitadel.WithInsecure(),
			zitadel.WithTokenSource(noToken{}),
			zitadel.WithUnaryInterceptors(routeUnary),
			zitadel.WithStreamInterceptors(routeStream),
			zitadel.WithDialOptions(grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
				return nil, errRouterOnly
			})),
		},
	}
}

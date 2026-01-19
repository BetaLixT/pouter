package pouter

import (
	"net/http"
)

type Registerable interface {
	getRouter() *Router
	getFullPath(path string) string
	getMiddlewares() []Middleware
	getTags() []string
	getSecurity() []SecurityReq
}

type Group struct {
	router      *Router
	parent      *Group
	pathPrefix  string
	middlewares []Middleware
	tags        []string
	security    []SecurityReq
}

func (r *Router) Group(pathPrefix string) *Group {
	return &Group{
		router:     r,
		pathPrefix: pathPrefix,
	}
}

func (g *Group) Group(pathPrefix string) *Group {
	return &Group{
		router:     g.router,
		parent:     g,
		pathPrefix: pathPrefix,
	}
}

func (g *Group) Use(middlewares ...Middleware) *Group {
	g.middlewares = append(g.middlewares, middlewares...)
	return g
}

func (g *Group) WithTags(tags ...string) *Group {
	g.tags = append(g.tags, tags...)
	return g
}

func (g *Group) WithSecurity(securityName string, scopes ...string) *Group {
	g.security = append(g.security, SecurityReq{securityName: scopes})
	return g
}

func (g *Group) getRouter() *Router {
	return g.router
}

func (g *Group) getFullPath(path string) string {
	prefix := g.pathPrefix
	if g.parent != nil {
		prefix = g.parent.getFullPath(g.pathPrefix)
	}
	return prefix + path
}

func (g *Group) getMiddlewares() []Middleware {
	var middlewares []Middleware
	if g.parent != nil {
		middlewares = g.parent.getMiddlewares()
	}
	return append(middlewares, g.middlewares...)
}

func (g *Group) getTags() []string {
	var tags []string
	if g.parent != nil {
		tags = g.parent.getTags()
	}
	return append(tags, g.tags...)
}

func (g *Group) getSecurity() []SecurityReq {
	var security []SecurityReq
	if g.parent != nil {
		security = g.parent.getSecurity()
	}
	return append(security, g.security...)
}

func (r *Router) getRouter() *Router {
	return r
}

func (r *Router) getFullPath(path string) string {
	return path
}

func (r *Router) getMiddlewares() []Middleware {
	return nil
}

func (r *Router) getTags() []string {
	return nil
}

func (r *Router) getSecurity() []SecurityReq {
	return nil
}

func (r *Router) AddSecurityScheme(name string, scheme SecurityScheme) *Router {
	if r.spec.Components.SecuritySchemes == nil {
		r.spec.Components.SecuritySchemes = make(map[string]*SecurityScheme)
	}
	r.spec.Components.SecuritySchemes[name] = &scheme
	return r
}

func BearerAuth() SecurityScheme {
	return SecurityScheme{
		Type:         "http",
		Scheme:       "bearer",
		BearerFormat: "JWT",
	}
}

func APIKeyAuth(name string, in string) SecurityScheme {
	return SecurityScheme{
		Type: "apiKey",
		Name: name,
		In:   in,
	}
}

func BasicAuth() SecurityScheme {
	return SecurityScheme{
		Type:   "http",
		Scheme: "basic",
	}
}

func OAuth2Implicit(authURL string, scopes map[string]string) SecurityScheme {
	return SecurityScheme{
		Type: "oauth2",
		Flows: &OAuthFlows{
			Implicit: &OAuthFlow{
				AuthorizationURL: authURL,
				Scopes:           scopes,
			},
		},
	}
}

func OAuth2AuthorizationCode(authURL, tokenURL string, scopes map[string]string) SecurityScheme {
	return SecurityScheme{
		Type: "oauth2",
		Flows: &OAuthFlows{
			AuthorizationCode: &OAuthFlow{
				AuthorizationURL: authURL,
				TokenURL:         tokenURL,
				Scopes:           scopes,
			},
		},
	}
}

func wrapWithMiddleware(handler http.Handler, middlewares []Middleware) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		handler = middlewares[i](handler)
	}
	return handler
}

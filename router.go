package pouter

import (
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"reflect"
	"strconv"
	"strings"
)

type RouterBuilder struct {
	basePath string
	info     Info
	servers  []Server
	mux      *http.ServeMux
}

func NewRouterBuilder() *RouterBuilder {
	return &RouterBuilder{
		info: Info{
			Title:   "API",
			Version: "1.0.0",
		},
	}
}

func (b *RouterBuilder) WithBasePath(path string) *RouterBuilder {
	b.basePath = path
	return b
}

func (b *RouterBuilder) WithInfo(title, version, description string) *RouterBuilder {
	b.info.Title = title
	b.info.Version = version
	b.info.Description = description
	return b
}

func (b *RouterBuilder) WithServer(url, description string) *RouterBuilder {
	b.servers = append(b.servers, Server{
		URL:         url,
		Description: description,
	})
	return b
}

func (b *RouterBuilder) WithMux(mux *http.ServeMux) *RouterBuilder {
	b.mux = mux
	return b
}

func (b *RouterBuilder) Build() *Router {
	spec := NewOpenAPISpec(b.info.Title, b.info.Version)
	spec.Info = b.info
	spec.Servers = b.servers

	mux := b.mux
	if mux == nil {
		mux = http.NewServeMux()
	}

	return &Router{
		endpoints: make([]endpointMeta, 0),
		mux:       mux,
		spec:      spec,
		generator: NewSchemaGenerator(),
		basePath:  b.basePath,
	}
}

type Router struct {
	endpoints []endpointMeta
	mux       *http.ServeMux
	spec      *OpenAPISpec
	generator *SchemaGenerator
	basePath  string
}

func Register[In, Out any](target Registerable, e Endpoint[In, Out]) {
	router := target.getRouter()
	meta := extractMeta(e)

	meta.path = target.getFullPath(e.Path)

	groupTags := target.getTags()
	if len(groupTags) > 0 {
		meta.tags = append(groupTags, meta.tags...)
	}

	meta.security = target.getSecurity()
	meta.middlewares = target.getMiddlewares()

	router.endpoints = append(router.endpoints, meta)
	router.registerSchemas(meta)
	router.addToSpec(meta)
	router.registerHandler(meta)
}

func (r *Router) registerSchemas(meta endpointMeta) {
	if meta.binder != nil && meta.binder.hasBodyFields {
		bodyBindings := getBodyBindings(meta.binder)
		if len(bodyBindings) == len(meta.binder.bindings) {
			r.generator.Generate(meta.inType)
		}
	}

	if meta.responseBodyType != nil && meta.responseBodyType != reflect.TypeOf(Empty{}) {
		r.generator.Generate(meta.responseBodyType)
	}

	for _, errResp := range meta.errors {
		if errResp.Schema != nil {
			r.generator.Generate(reflect.TypeOf(errResp.Schema))
		}
	}

	r.spec.Components.Schemas = r.generator.GetDefinitions()
}

func (r *Router) addToSpec(meta endpointMeta) {
	openAPIPath := r.basePath + meta.path

	pathItem, exists := r.spec.Paths[openAPIPath]
	if !exists {
		pathItem = PathItem{}
	}

	op := &Operation{
		Summary:     meta.summary,
		Description: meta.description,
		Tags:        meta.tags,
		OperationID: meta.operationID,
		Deprecated:  meta.deprecated,
		Responses:   make(map[string]APIResponse),
	}

	op.Parameters = r.extractParameters(meta)

	if meta.binder != nil && meta.binder.hasFileFields {
		op.RequestBody = r.generateMultipartBody(meta)
	} else if meta.binder != nil && meta.binder.hasBodyFields {
		bodySchema := r.generateBodySchema(meta)
		if bodySchema != nil {
			op.RequestBody = &RequestBody{
				Required: true,
				Content: map[string]MediaType{
					"application/json": {Schema: bodySchema},
				},
			}
		}
	}

	if meta.responseBodyType != nil && meta.responseBodyType != reflect.TypeOf(Empty{}) {
		schema, _ := r.generator.Generate(meta.responseBodyType)
		op.Responses[strconv.Itoa(meta.successCode)] = APIResponse{
			Description: "Successful response",
			Content: map[string]MediaType{
				"application/json": {Schema: schema},
			},
		}
	} else {
		op.Responses[strconv.Itoa(meta.successCode)] = APIResponse{
			Description: "Successful response",
		}
	}

	for _, errResp := range meta.errors {
		resp := APIResponse{
			Description: errResp.Description,
		}
		if errResp.Schema != nil {
			schema, _ := r.generator.Generate(reflect.TypeOf(errResp.Schema))
			resp.Content = map[string]MediaType{
				"application/json": {Schema: schema},
			}
		}
		op.Responses[strconv.Itoa(errResp.StatusCode)] = resp
	}

	if len(meta.security) > 0 {
		op.Security = meta.security
	}

	switch strings.ToUpper(meta.method) {
	case "GET":
		pathItem.Get = op
	case "POST":
		pathItem.Post = op
	case "PUT":
		pathItem.Put = op
	case "DELETE":
		pathItem.Delete = op
	case "PATCH":
		pathItem.Patch = op
	case "OPTIONS":
		pathItem.Options = op
	case "HEAD":
		pathItem.Head = op
	}

	r.spec.Paths[openAPIPath] = pathItem
}

func (r *Router) extractParameters(meta endpointMeta) []*Parameter {
	if meta.binder == nil {
		return nil
	}

	var params []*Parameter

	for _, binding := range meta.binder.bindings {
		if binding.source == sourceBody {
			continue
		}

		param := &Parameter{
			Name:     binding.name,
			Required: binding.isRequired,
			Schema:   r.typeToSchema(binding.fieldType),
		}

		switch binding.source {
		case sourcePath:
			param.In = "path"
			param.Required = true
		case sourceQuery:
			param.In = "query"
		case sourceHeader:
			param.In = "header"
		case sourceFile:
			param.In = "file"
		}

		params = append(params, param)
	}

	return params
}

func (r *Router) generateBodySchema(meta endpointMeta) *Schema {
	if meta.binder == nil || !meta.binder.hasBodyFields {
		return nil
	}

	bodyBindings := getBodyBindings(meta.binder)
	if len(bodyBindings) == 0 {
		return nil
	}

	if len(bodyBindings) == len(meta.binder.bindings) {
		schema, _ := r.generator.Generate(meta.inType)
		return schema
	}

	schema := &Schema{
		Type:       "object",
		Properties: make(map[string]*Schema),
	}

	var required []string

	for _, binding := range bodyBindings {
		fieldSchema := r.typeToSchema(binding.fieldType)
		schema.Properties[binding.name] = fieldSchema

		if binding.isRequired {
			required = append(required, binding.name)
		}
	}

	if len(required) > 0 {
		schema.Required = required
	}

	return schema
}

func (r *Router) generateMultipartBody(meta endpointMeta) *RequestBody {
	schema := &Schema{
		Type:       "object",
		Properties: make(map[string]*Schema),
	}
	var required []string

	for _, binding := range meta.binder.bindings {
		switch binding.source {
		case sourceFile:
			schema.Properties[binding.name] = &Schema{Type: "string", Format: "binary"}
			if binding.isRequired {
				required = append(required, binding.name)
			}
		case sourceBody:
			schema.Properties[binding.name] = r.typeToSchema(binding.fieldType)
			if binding.isRequired {
				required = append(required, binding.name)
			}
		}
	}

	if len(required) > 0 {
		schema.Required = required
	}

	return &RequestBody{
		Required: true,
		Content: map[string]MediaType{
			"multipart/form-data": {Schema: schema},
		},
	}
}

func (r *Router) typeToSchema(t reflect.Type) *Schema {
	if t.Kind() == reflect.Ptr {
		schema := r.typeToSchema(t.Elem())
		schema.Nullable = true
		return schema
	}

	switch t.Kind() {
	case reflect.String:
		return &Schema{Type: "string"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32:
		return &Schema{Type: "integer", Format: "int32"}
	case reflect.Int64:
		return &Schema{Type: "integer", Format: "int64"}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32:
		return &Schema{Type: "integer", Format: "int32"}
	case reflect.Uint64:
		return &Schema{Type: "integer", Format: "int64"}
	case reflect.Float32:
		return &Schema{Type: "number", Format: "float"}
	case reflect.Float64:
		return &Schema{Type: "number", Format: "double"}
	case reflect.Bool:
		return &Schema{Type: "boolean"}
	case reflect.Slice, reflect.Array:
		return &Schema{Type: "array", Items: r.typeToSchema(t.Elem())}
	case reflect.Struct:
		schema, _ := r.generator.Generate(t)
		return schema
	default:
		return &Schema{Type: "string"}
	}
}

func (r *Router) registerHandler(meta endpointMeta) {
	fullPath := r.basePath + meta.path
	muxPattern := meta.method + " " + fullPath

	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.handleRequest(w, req, meta)
	})

	if len(meta.middlewares) > 0 {
		handler = wrapWithMiddleware(handler, meta.middlewares)
	}

	r.mux.Handle(muxPattern, handler)
}

func (r *Router) handleRequest(w http.ResponseWriter, req *http.Request, meta endpointMeta) {
	ctx := req.Context()

	pathParamNames := getPathParamBindings(meta.binder)
	pathParams := make(map[string]string, len(pathParamNames))
	for _, name := range pathParamNames {
		pathParams[name] = req.PathValue(name)
	}

	var body []byte
	var form *multipart.Form
	var err error

	if meta.binder != nil && meta.binder.hasFileFields {
		if err = req.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, fmt.Sprintf(`{"error": "failed to parse multipart form: %s"}`, err.Error()), http.StatusBadRequest)
			return
		}
		form = req.MultipartForm
	} else if req.Body != nil && req.ContentLength > 0 {
		body, err = io.ReadAll(req.Body)
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error": "failed to read request body: %s"}`, err.Error()), http.StatusBadRequest)
			return
		}
	}

	respBody, statusCode, respHeaders, err := meta.httpHandler(ctx, pathParams, req.URL.Query(), req.Header, body, form)
	if err != nil {
		r.writeErrorResponse(w, err)
		return
	}

	for k, v := range respHeaders {
		w.Header().Set(k, v)
	}

	if respBody != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		if err := json.NewEncoder(w).Encode(respBody); err != nil {
			return
		}
	} else {
		w.WriteHeader(statusCode)
	}
}

func (r *Router) writeErrorResponse(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError

	if se, ok := err.(StatusError); ok {
		status = se.StatusCode()
	}

	if he, ok := err.(HeadersError); ok {
		for k, v := range he.Headers() {
			for _, val := range v {
				w.Header().Add(k, val)
			}
		}
	}

	errBody := ErrorResponseBody{
		Status: status,
		Title:  http.StatusText(status),
		Detail: err.Error(),
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(errBody)
}

func (r *Router) OpenAPISpec() *OpenAPISpec {
	return r.spec
}

func (r *Router) OpenAPIJSON() ([]byte, error) {
	return json.MarshalIndent(r.spec, "", "  ")
}

func (r *Router) ServeOpenAPI(path string) {
	r.mux.HandleFunc("GET "+path, func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		data, err := r.OpenAPIJSON()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Write(data)
	})
}

func (r *Router) ServeScalar(path string, specPath string) {
	r.mux.HandleFunc("GET "+path, func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		html := `<!doctype html>
<html>
<head>
<title>` + r.spec.Info.Title + ` - API Reference</title>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
</head>
<body>
<div id="app"></div>
<script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
<script>
Scalar.createApiReference('#app', {
url: '` + specPath + `'
})
</script>
</body>
</html>`
		w.Write([]byte(html))
	})
}

func (r *Router) Handler() http.Handler {
	return r.mux
}

func (r *Router) ListenAndServe(addr string) error {
	return http.ListenAndServe(addr, r.mux)
}

package pouter

import (
	"context"
	"mime/multipart"
	"reflect"
	"regexp"
)

type HandlerFunc[In, Out any] func(
	ctx context.Context,
	req In,
) (Out, error)

type Response[T any] struct {
	Body       T
	StatusCode int
	Headers    map[string]string
}

func NewResponse[T any](body T) *Response[T] {
	return &Response[T]{
		Body:    body,
		Headers: make(map[string]string),
	}
}

func (r *Response[T]) WithStatus(code int) *Response[T] {
	r.StatusCode = code
	return r
}

func (r *Response[T]) WithHeader(key, value string) *Response[T] {
	if r.Headers == nil {
		r.Headers = make(map[string]string)
	}
	r.Headers[key] = value
	return r
}

type ErrorResponse struct {
	StatusCode  int
	Description string
	Schema      any
}

type Endpoint[In, Out any] struct {
	Method             string
	Path               string
	Handler            HandlerFunc[In, Out]
	DefaultSuccessCode int
	Summary            string
	Description        string
	Tags               []string
	OperationID        string
	Deprecated         bool
	Errors             []ErrorResponse
}

type httpHandler func(
	ctx context.Context,
	pathParams map[string]string,
	queryParams map[string][]string,
	headers map[string][]string,
	body []byte,
	form *multipart.Form,
) (
	respBody any,
	statusCode int,
	respHeaders map[string]string,
	err error,
)

type endpointMeta struct {
	method           string
	path             string
	handler          any
	httpHandler      httpHandler
	inType           reflect.Type
	outType          reflect.Type
	responseBodyType reflect.Type
	binder           *requestBinder
	successCode      int
	summary          string
	description      string
	tags             []string
	operationID      string
	deprecated       bool
	errors           []ErrorResponse
	middlewares      []Middleware
	security         []SecurityReq
}

func extractMeta[In, Out any](e Endpoint[In, Out]) endpointMeta {
	var in In
	var out Out

	successCode := e.DefaultSuccessCode
	if successCode == 0 {
		successCode = 200
	}

	inType := reflect.TypeOf(in)
	outType := reflect.TypeOf(out)

	responseBodyType := outType
	if outType != nil && outType.Kind() == reflect.Ptr && outType.Elem().Name() == "Response" {
		elemType := outType.Elem()
		if elemType.NumField() >= 1 {
			if bodyField, hasBody := elemType.FieldByName("Body"); hasBody {
				responseBodyType = bodyField.Type
			}
		}
	}

	binder := analyzeRequestType(inType)

	handler := createHTTPHandler(e.Handler, binder, successCode)

	return endpointMeta{
		method:           e.Method,
		path:             e.Path,
		handler:          e.Handler,
		httpHandler:      handler,
		inType:           inType,
		outType:          outType,
		responseBodyType: responseBodyType,
		binder:           binder,
		successCode:      successCode,
		summary:          e.Summary,
		description:      e.Description,
		tags:             e.Tags,
		operationID:      e.OperationID,
		deprecated:       e.Deprecated,
		errors:           e.Errors,
	}
}

func extractPathParamNames(path string) []string {
	re := regexp.MustCompile(`\{([^}]+)\}`)
	matches := re.FindAllStringSubmatch(path, -1)
	names := make([]string, 0, len(matches))
	for _, match := range matches {
		names = append(names, match[1])
	}
	return names
}

func createHTTPHandler[In, Out any](
	handler HandlerFunc[In, Out],
	binder *requestBinder,
	defaultStatusCode int,
) httpHandler {
	var in In
	inType := reflect.TypeOf(in)
	isEmptyIn := inType == reflect.TypeOf(Empty{})

	var out Out
	outType := reflect.TypeOf(out)
	isEmptyOut := outType == reflect.TypeOf(Empty{})

	isResponseWrapper := false
	if outType != nil && outType.Kind() == reflect.Ptr && outType.Elem().Name() == "Response" {
		elemType := outType.Elem()
		if elemType.NumField() >= 3 {
			if _, hasBody := elemType.FieldByName("Body"); hasBody {
				if _, hasStatus := elemType.FieldByName("StatusCode"); hasStatus {
					if _, hasHeaders := elemType.FieldByName("Headers"); hasHeaders {
						isResponseWrapper = true
					}
				}
			}
		}
	}

	return func(ctx context.Context, pathParams map[string]string, queryParams map[string][]string, headers map[string][]string, body []byte, form *multipart.Form) (any, int, map[string]string, error) {
		var req In

		if !isEmptyIn {
			val, err := bindRequest(binder, inType, pathParams, queryParams, headers, body, form)
			if err != nil {
				return nil, 0, nil, Error400BadRequest(err.Error())
			}
			req = val.Interface().(In)
		}

		resp, err := handler(ctx, req)
		if err != nil {
			return nil, 0, nil, err
		}

		if isEmptyOut {
			return nil, defaultStatusCode, nil, nil
		}

		if isResponseWrapper {
			respVal := reflect.ValueOf(resp)
			if respVal.IsNil() {
				return nil, defaultStatusCode, nil, nil
			}

			respElem := respVal.Elem()
			bodyVal := respElem.FieldByName("Body").Interface()
			statusCode := int(respElem.FieldByName("StatusCode").Int())
			headersVal := respElem.FieldByName("Headers")

			if statusCode == 0 {
				statusCode = defaultStatusCode
			}

			var respHeaders map[string]string
			if !headersVal.IsNil() {
				respHeaders = headersVal.Interface().(map[string]string)
			}

			return bodyVal, statusCode, respHeaders, nil
		}
		return resp, defaultStatusCode, nil, nil
	}
}

type Empty struct{}

func GET[In, Out any](path string, handler HandlerFunc[In, Out]) Endpoint[In, Out] {
	return Endpoint[In, Out]{
		Method:  "GET",
		Path:    path,
		Handler: handler,
	}
}

func POST[In, Out any](path string, handler HandlerFunc[In, Out]) Endpoint[In, Out] {
	return Endpoint[In, Out]{
		Method:  "POST",
		Path:    path,
		Handler: handler,
	}
}

func PUT[In, Out any](path string, handler HandlerFunc[In, Out]) Endpoint[In, Out] {
	return Endpoint[In, Out]{
		Method:  "PUT",
		Path:    path,
		Handler: handler,
	}
}

func DELETE[In, Out any](path string, handler HandlerFunc[In, Out]) Endpoint[In, Out] {
	return Endpoint[In, Out]{
		Method:  "DELETE",
		Path:    path,
		Handler: handler,
	}
}

func PATCH[In, Out any](path string, handler HandlerFunc[In, Out]) Endpoint[In, Out] {
	return Endpoint[In, Out]{
		Method:  "PATCH",
		Path:    path,
		Handler: handler,
	}
}

func (e Endpoint[In, Out]) WithSummary(summary string) Endpoint[In, Out] {
	e.Summary = summary
	return e
}

func (e Endpoint[In, Out]) WithDescription(desc string) Endpoint[In, Out] {
	e.Description = desc
	return e
}

func (e Endpoint[In, Out]) WithTags(tags ...string) Endpoint[In, Out] {
	e.Tags = tags
	return e
}

func (e Endpoint[In, Out]) WithOperationID(id string) Endpoint[In, Out] {
	e.OperationID = id
	return e
}

func (e Endpoint[In, Out]) WithSuccessCode(code int) Endpoint[In, Out] {
	e.DefaultSuccessCode = code
	return e
}

func (e Endpoint[In, Out]) WithErrors(errors ...ErrorResponse) Endpoint[In, Out] {
	e.Errors = append(e.Errors, errors...)
	return e
}

func (e Endpoint[In, Out]) AsDeprecated() Endpoint[In, Out] {
	e.Deprecated = true
	return e
}

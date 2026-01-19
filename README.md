# pouter

Type-safe HTTP router for Go that generates OpenAPI documentation from your code.

## Usage

```go
type GetUserRequest struct {
    ID string `path:"id"`
}

type User struct {
    ID   string `json:"id"`
    Name string `json:"name"`
}

func getUser(ctx context.Context, req GetUserRequest) (User, error) {
    return User{ID: req.ID, Name: "John"}, nil
}

func main() {
    router := pouter.NewRouterBuilder().
        WithInfo("User Service", "1.0.0", "").
        Build()

    pouter.Register(router, pouter.GET("/users/{id}", getUser))

    router.ServeOpenAPI("/openapi.json")
    router.ServeScalar("/docs", "/openapi.json")
    router.ListenAndServe(":8080")
}
```

## Install

```
go get github.com/BetaLixT/pouter
```

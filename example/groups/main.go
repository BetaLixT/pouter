package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/BetaLixT/pouter"
)

// --- Request Models ---

// ListUsersRequest demonstrates query parameter binding
type ListUsersRequest struct {
	Limit  *int    `query:"limit" description:"Maximum number of users to return"`
	Offset *int    `query:"offset" description:"Number of users to skip"`
	Search *string `query:"search" description:"Search term for filtering users"`
}

// GetUserRequest demonstrates path parameter binding
type GetUserRequest struct {
	ID string `path:"id" description:"User ID"`
}

// CreateUserRequest demonstrates body binding (json tags)
type CreateUserRequest struct {
	Name  string `json:"name" description:"User's full name"`
	Email string `json:"email" format:"email" description:"User's email address"`
	Age   int    `json:"age,omitempty" description:"User's age"`
}

// UpdateUserRequest demonstrates mixed path and body binding
type UpdateUserRequest struct {
	ID    string  `path:"id" description:"User ID"`
	Name  *string `json:"name,omitempty" description:"User's full name"`
	Email *string `json:"email,omitempty" format:"email" description:"User's email address"`
	Age   *int    `json:"age,omitempty" description:"User's age"`
}

// DeleteUserRequest demonstrates path parameter binding
type DeleteUserRequest struct {
	ID string `path:"id" description:"User ID"`
}

// --- Response Models ---

type User struct {
	ID    string `json:"id" description:"Unique user identifier"`
	Name  string `json:"name" description:"User's full name"`
	Email string `json:"email" description:"User's email address"`
	Age   int    `json:"age,omitempty" description:"User's age"`
}

type UserList struct {
	Users  []User `json:"users" description:"List of users"`
	Total  int    `json:"total" description:"Total number of users"`
	Limit  int    `json:"limit,omitempty" description:"Limit used"`
	Offset int    `json:"offset,omitempty" description:"Offset used"`
}

type HealthResponse struct {
	Status string `json:"status" description:"Health status"`
}

// --- In-memory storage ---

var users = map[string]User{
	"1": {ID: "1", Name: "John Doe", Email: "john@example.com", Age: 30},
	"2": {ID: "2", Name: "Jane Smith", Email: "jane@example.com", Age: 25},
}

var nextID = 3

// --- Middleware ---

// LoggingMiddleware logs all requests
func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("[%s] %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

// AuthMiddleware checks for a valid bearer token
func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			http.Error(w, `{"status":401,"title":"Unauthorized","detail":"missing bearer token"}`, http.StatusUnauthorized)
			return
		}
		// In a real app, validate the token here
		next.ServeHTTP(w, r)
	})
}

// AdminMiddleware checks for admin role (simplified)
func AdminMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// In a real app, check user role from token/session
		role := r.Header.Get("X-User-Role")
		if role != "admin" {
			http.Error(w, `{"status":403,"title":"Forbidden","detail":"admin access required"}`, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// --- Handlers ---

func healthCheck(ctx context.Context, req pouter.Empty) (HealthResponse, error) {
	return HealthResponse{Status: "ok"}, nil
}

func listUsers(ctx context.Context, req ListUsersRequest) (UserList, error) {
	userList := make([]User, 0, len(users))
	for _, u := range users {
		userList = append(userList, u)
	}

	limit := len(userList)
	offset := 0
	if req.Limit != nil {
		limit = *req.Limit
	}
	if req.Offset != nil {
		offset = *req.Offset
	}

	if offset > len(userList) {
		userList = []User{}
	} else if offset+limit > len(userList) {
		userList = userList[offset:]
	} else {
		userList = userList[offset : offset+limit]
	}

	return UserList{
		Users:  userList,
		Total:  len(users),
		Limit:  limit,
		Offset: offset,
	}, nil
}

func getUser(ctx context.Context, req GetUserRequest) (User, error) {
	user, ok := users[req.ID]
	if !ok {
		return User{}, pouter.Error404NotFound("user %s not found", req.ID)
	}
	return user, nil
}

func createUser(ctx context.Context, req CreateUserRequest) (User, error) {
	if req.Name == "" {
		return User{}, pouter.Error400BadRequest("name is required")
	}
	if req.Email == "" {
		return User{}, pouter.Error400BadRequest("email is required")
	}

	id := fmt.Sprintf("%d", nextID)
	nextID++

	user := User{
		ID:    id,
		Name:  req.Name,
		Email: req.Email,
		Age:   req.Age,
	}
	users[id] = user

	return user, nil
}

func updateUser(ctx context.Context, req UpdateUserRequest) (User, error) {
	user, ok := users[req.ID]
	if !ok {
		return User{}, pouter.Error404NotFound("user %s not found", req.ID)
	}

	if req.Name != nil {
		user.Name = *req.Name
	}
	if req.Email != nil {
		user.Email = *req.Email
	}
	if req.Age != nil {
		user.Age = *req.Age
	}

	users[req.ID] = user
	return user, nil
}

func deleteUser(ctx context.Context, req DeleteUserRequest) (pouter.Empty, error) {
	if _, ok := users[req.ID]; !ok {
		return pouter.Empty{}, pouter.Error404NotFound("user %s not found", req.ID)
	}
	delete(users, req.ID)
	return pouter.Empty{}, nil
}

func main() {
	// Create router with configuration
	router := pouter.NewRouterBuilder().
		WithInfo("User API", "1.0.0", "API demonstrating groups, middleware, and security").
		WithServer("http://localhost:8080", "Local development server").
		WithBasePath("/api/v1").
		Build()

	// Add security schemes to OpenAPI spec
	router.AddSecurityScheme("bearerAuth", pouter.BearerAuth())
	router.AddSecurityScheme("apiKey", pouter.APIKeyAuth("X-API-Key", "header"))

	// --- Public routes (no auth required) ---
	public := router.Group("").
		WithTags("public").
		Use(LoggingMiddleware)

	pouter.Register(public,
		pouter.GET("/health", healthCheck).
			WithSummary("Health check").
			WithDescription("Returns the health status of the API").
			WithOperationID("healthCheck"),
	)

	// --- Authenticated routes (bearer token required) ---
	auth := router.Group("/users").
		WithTags("users").
		WithSecurity("bearerAuth").
		Use(LoggingMiddleware, AuthMiddleware)

	pouter.Register(auth,
		pouter.GET("", listUsers).
			WithSummary("List all users").
			WithDescription("Returns a list of all users with optional pagination").
			WithOperationID("listUsers"),
	)

	pouter.Register(auth,
		pouter.GET("/{id}", getUser).
			WithSummary("Get a user by ID").
			WithDescription("Returns a single user by their unique identifier").
			WithOperationID("getUser").
			WithErrors(
				pouter.ErrorResponse{StatusCode: 404, Description: "User not found", Schema: pouter.ErrorResponseBody{}},
			),
	)

	pouter.Register(auth,
		pouter.POST("", createUser).
			WithSummary("Create a new user").
			WithDescription("Creates a new user with the provided information").
			WithOperationID("createUser").
			WithSuccessCode(201).
			WithErrors(
				pouter.ErrorResponse{StatusCode: 400, Description: "Invalid request body", Schema: pouter.ErrorResponseBody{}},
			),
	)

	// --- Admin routes (bearer token + admin role required) ---
	admin := router.Group("/users").
		WithTags("users", "admin").
		WithSecurity("bearerAuth").
		Use(LoggingMiddleware, AuthMiddleware, AdminMiddleware)

	pouter.Register(admin,
		pouter.PATCH("/{id}", updateUser).
			WithSummary("Update a user").
			WithDescription("Updates an existing user (admin only)").
			WithOperationID("updateUser").
			WithErrors(
				pouter.ErrorResponse{StatusCode: 404, Description: "User not found", Schema: pouter.ErrorResponseBody{}},
				pouter.ErrorResponse{StatusCode: 400, Description: "Invalid request body", Schema: pouter.ErrorResponseBody{}},
			),
	)

	pouter.Register(admin,
		pouter.DELETE("/{id}", deleteUser).
			WithSummary("Delete a user").
			WithDescription("Deletes a user (admin only)").
			WithOperationID("deleteUser").
			WithSuccessCode(204).
			WithErrors(
				pouter.ErrorResponse{StatusCode: 404, Description: "User not found", Schema: pouter.ErrorResponseBody{}},
			),
	)

	// Serve OpenAPI spec
	router.ServeOpenAPI("/openapi.json")

	// Print the generated OpenAPI spec
	spec, _ := router.OpenAPIJSON()
	fmt.Println("Generated OpenAPI Spec:")
	fmt.Println(string(spec))
	fmt.Println("\n---")

	// Start the server
	log.Println("Starting server on :8080")
	log.Println("OpenAPI spec available at http://localhost:8080/openapi.json")
	log.Println("")
	log.Println("Try these commands:")
	log.Println("  curl http://localhost:8080/api/v1/health")
	log.Println("  curl http://localhost:8080/api/v1/users -H 'Authorization: Bearer token123'")
	log.Println("  curl -X DELETE http://localhost:8080/api/v1/users/1 -H 'Authorization: Bearer token123' -H 'X-User-Role: admin'")
	if err := router.ListenAndServe(":8080"); err != nil {
		log.Fatal(err)
	}
}

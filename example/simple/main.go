package main

import (
	"context"
	"fmt"
	"log"

	"github.com/BetaLixT/pouter"
)

// --- Request Models ---
// Fields are tagged with their source: path, query, header, or json (body)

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

// --- In-memory storage ---

var users = map[string]User{
	"1": {ID: "1", Name: "John Doe", Email: "john@example.com", Age: 30},
	"2": {ID: "2", Name: "Jane Smith", Email: "jane@example.com", Age: 25},
}

var nextID = 3

// --- Handlers ---

func listUsers(ctx context.Context, req ListUsersRequest) (UserList, error) {
	userList := make([]User, 0, len(users))
	for _, u := range users {
		userList = append(userList, u)
	}

	// Apply limit and offset if provided
	limit := len(userList)
	offset := 0
	if req.Limit != nil {
		limit = *req.Limit
	}
	if req.Offset != nil {
		offset = *req.Offset
	}

	// Simple pagination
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
	// Validate input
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
		WithInfo("User API", "1.0.0", "A simple user management API demonstrating field-level binding").
		WithServer("http://localhost:8080", "Local development server").
		WithBasePath("/api/v1").
		Build()

	// Register endpoints with full OpenAPI metadata
	pouter.Register(router,
		pouter.GET("/users", listUsers).
			WithSummary("List all users").
			WithDescription("Returns a list of all users with optional pagination").
			WithTags("users").
			WithOperationID("listUsers"),
	)

	pouter.Register(router,
		pouter.GET("/users/{id}", getUser).
			WithSummary("Get a user by ID").
			WithDescription("Returns a single user by their unique identifier").
			WithTags("users").
			WithOperationID("getUser").
			WithErrors(
				pouter.ErrorResponse{StatusCode: 404, Description: "User not found", Schema: pouter.ErrorResponseBody{}},
			),
	)

	pouter.Register(router,
		pouter.POST("/users", createUser).
			WithSummary("Create a new user").
			WithDescription("Creates a new user with the provided information").
			WithTags("users").
			WithOperationID("createUser").
			WithSuccessCode(201).
			WithErrors(
				pouter.ErrorResponse{StatusCode: 400, Description: "Invalid request body", Schema: pouter.ErrorResponseBody{}},
			),
	)

	pouter.Register(router,
		pouter.PATCH("/users/{id}", updateUser).
			WithSummary("Update a user").
			WithDescription("Updates an existing user with the provided fields").
			WithTags("users").
			WithOperationID("updateUser").
			WithErrors(
				pouter.ErrorResponse{StatusCode: 404, Description: "User not found", Schema: pouter.ErrorResponseBody{}},
				pouter.ErrorResponse{StatusCode: 400, Description: "Invalid request body", Schema: pouter.ErrorResponseBody{}},
			),
	)

	pouter.Register(router,
		pouter.DELETE("/users/{id}", deleteUser).
			WithSummary("Delete a user").
			WithDescription("Deletes a user by their unique identifier").
			WithTags("users").
			WithOperationID("deleteUser").
			WithSuccessCode(204).
			WithErrors(
				pouter.ErrorResponse{StatusCode: 404, Description: "User not found", Schema: pouter.ErrorResponseBody{}},
			),
	)

	// Serve OpenAPI spec at /openapi.json

	router.ServeOpenAPI("/api/openapi.json")
	router.ServeScalar("/api/docs", "/api/openapi.json")

	// Print the generated OpenAPI spec
	spec, _ := router.OpenAPIJSON()
	fmt.Println("Generated OpenAPI Spec:")
	fmt.Println(string(spec))
	fmt.Println("\n---")

	// Start the server
	log.Println("Starting server on :8080")
	log.Println("OpenAPI spec available at http://localhost:8080/openapi.json")
	if err := router.ListenAndServe(":8080"); err != nil {
		log.Fatal(err)
	}
}

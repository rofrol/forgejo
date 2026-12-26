// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package repo

import (
	"forgejo.org/routers/api/v1/projects"
	"forgejo.org/services/context"
)

// CreateProject creates a project for the user/org/repo
func (Project) CreateProject(ctx *context.APIContext) {
	// swagger:operation POST /repos/{username}/{reponame}/projects repository repoCreateProject
	// ---
	// summary: Create a project for a user
	// consumes:
	// - application/json
	// produces:
	// - application/json
	// parameters:
	// - name: username
	//   in: path
	//   description: name of the user
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: body
	//   in: body
	//   required: true
	//   schema:
	// 		 "$ref": "#/definitions/CreateOrUpdateProjectOptions"
	// responses:
	//   "201":
	//     "$ref": "#/responses/Project"
	//   "422":
	//     "$ref": "#/responses/validationError"

	projects.CreateProject(ctx)
}

// ListProjects gets a list of projects according to query parameters
func (Project) ListProjects(ctx *context.APIContext) {
	// swagger:operation GET /repos/{username}/{reponame}/projects repository repoListProjects
	// ---
	// summary: Get a list of projects
	// produces:
	// - application/json
	// parameters:
	// - name: username
	//   in: path
	//   description: name of the user
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// responses:
	//   "200":
	//     "$ref": "#/responses/ProjectList"
	//   "404":
	//     "$ref": "#/responses/notFound"

	projects.ListProjects(ctx)
}

// GetProject gets a project by id
func (Project) GetProject(ctx *context.APIContext) {
	// swagger:operation GET /repos/{username}/{reponame}/projects/{project_id} repository repoGetProject
	// ---
	// summary: Get a project
	// produces:
	// - application/json
	// parameters:
	// - name: username
	//   in: path
	//   description: name of the user
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: project_id
	//   in: path
	//   description: the project id
	//   type: string
	//   required: true
	// responses:
	//   "200":
	//     "$ref": "#/responses/Project"
	//   "404":
	//     "$ref": "#/responses/notFound"
	//   "422":
	//     "$ref": "#/responses/validationError"

	projects.GetProject(ctx)
}

// UpdateProject updates a project by id
func (Project) UpdateProject(ctx *context.APIContext) {
	// swagger:operation PATCH /repos/{username}/{reponame}/projects/{project_id} repository repoUpdateProject
	// ---
	// summary: Update a project
	// consumes:
	// - application/json
	// parameters:
	// - name: username
	//   in: path
	//   description: name of the user
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: project_id
	//   in: path
	//   description: the project id
	//   type: string
	//   required: true
	// - name: project
	//   in: body
	//   required: true
	//   schema:
	// 		"$ref": "#/definitions/CreateOrUpdateProjectOptions"
	// responses:
	//   "204":
	//     "description": "Successful update returns 204 No Content"
	//   "404":
	//     "$ref": "#/responses/notFound"
	//   "422":
	//     "$ref": "#/responses/validationError"

	projects.UpdateProject(ctx)
}

// DeleteProject deletes a project by ID
func (Project) DeleteProject(ctx *context.APIContext) {
	// swagger:operation DELETE /repos/{username}/{reponame}/projects/{project_id} repository repoDeleteProject
	// ---
	// summary: Delete a project
	// parameters:
	// - name: username
	//   in: path
	//   description: name of the user
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: project_id
	//   in: path
	//   description: the project id
	//   type: string
	//   required: true
	// responses:
	//   "204":
	//     "description": "Successful delete returns 204 No Content"
	//   "404":
	//     "$ref": "#/responses/notFound"
	//   "422":
	//     "$ref": "#/responses/validationError"

	projects.DeleteProject(ctx)
}

// ListProjectIssues lists project issues
func (Project) ListProjectIssues(ctx *context.APIContext) {
	// swagger:operation GET /repos/{username}/{reponame}/projects/{project_id}/issues repository repoListProjectIssues
	// ---
	// summary: List issues of the project
	// produces:
	// - application/json
	// parameters:
	// - name: username
	//   in: path
	//   description: name of the user
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: project_id
	//   in: path
	//   description: the project id
	//   type: string
	//   required: true
	// responses:
	//   "200":
	//     "$ref": "#/responses/ProjectIssueList"
	//   "404":
	//     "$ref": "#/responses/notFound"
	//   "422":
	//     "$ref": "#/responses/validationError"

	projects.ListProjectIssues(ctx)
}

// CreateProjectIssue creates an issue in the default column of the project
func (Project) CreateProjectIssue(ctx *context.APIContext) {
	// swagger:operation POST /repos/{username}/{reponame}/projects/{project_id}/issues repository repoCreateProjectIssue
	// ---
	// summary: Add an issue to the project default column
	// consumes:
	// - application/json
	// produces:
	// - application/json
	// parameters:
	// - name: username
	//   in: path
	//   description: name of the user
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: project_id
	//   in: path
	//   description: the project id
	//   type: string
	//   required: true
	// - name: projectIssue
	//   in: body
	//   required: true
	//   schema:
	// 		"$ref": "#/definitions/CreateProjectIssueOptions"
	// responses:
	//   "201":
	//     "$ref": "#/responses/ProjectIssue"
	//   "404":
	//     "$ref": "#/responses/notFound"
	//   "422":
	//     "$ref": "#/responses/validationError"

	projects.CreateProjectIssue(ctx)
}

// ListProjectColumns lists the columns of a project in board order
func (Project) ListProjectColumns(ctx *context.APIContext) {
	// swagger:operation GET /repos/{username}/{reponame}/projects/{project_id}/columns repository repoListProjectColumns
	// ---
	// summary: List the columns of a project in board order
	// produces:
	// - application/json
	// parameters:
	// - name: username
	//   in: path
	//   description: owner of the repository
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: project_id
	//   in: path
	//   description: id of the project
	//   type: integer
	//   format: int64
	//   required: true
	// responses:
	//   "200":
	//     "$ref": "#/responses/ProjectColumnList"
	//   "403":
	//     "$ref": "#/responses/forbidden"
	//   "404":
	//     "$ref": "#/responses/notFound"

	projects.ListProjectColumns(ctx)
}

// CreateProjectColumn adds a column at the end of the board
func (Project) CreateProjectColumn(ctx *context.APIContext) {
	// swagger:operation POST /repos/{username}/{reponame}/projects/{project_id}/columns repository repoCreateProjectColumn
	// ---
	// summary: Add a column at the end of a project board
	// consumes:
	// - application/json
	// produces:
	// - application/json
	// parameters:
	// - name: username
	//   in: path
	//   description: owner of the repository
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: project_id
	//   in: path
	//   description: id of the project
	//   type: integer
	//   format: int64
	//   required: true
	// - name: body
	//   in: body
	//   required: true
	//   schema:
	//     "$ref": "#/definitions/CreateProjectColumnOptions"
	// responses:
	//   "201":
	//     "$ref": "#/responses/ProjectColumn"
	//   "403":
	//     "$ref": "#/responses/forbidden"
	//   "404":
	//     "$ref": "#/responses/notFound"
	//   "422":
	//     "$ref": "#/responses/validationError"
	//   "423":
	//     "$ref": "#/responses/repoArchivedError"

	projects.CreateProjectColumn(ctx)
}

// EditProjectColumn updates the title or color of a column
func (Project) EditProjectColumn(ctx *context.APIContext) {
	// swagger:operation PATCH /repos/{username}/{reponame}/projects/{project_id}/columns/{column_id} repository repoEditProjectColumn
	// ---
	// summary: Edit the title or color of a project column
	// consumes:
	// - application/json
	// parameters:
	// - name: username
	//   in: path
	//   description: owner of the repository
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: project_id
	//   in: path
	//   description: id of the project
	//   type: integer
	//   format: int64
	//   required: true
	// - name: column_id
	//   in: path
	//   description: id of the column
	//   type: integer
	//   format: int64
	//   required: true
	// - name: body
	//   in: body
	//   required: true
	//   schema:
	//     "$ref": "#/definitions/EditProjectColumnOptions"
	// responses:
	//   "204":
	//     "$ref": "#/responses/empty"
	//   "403":
	//     "$ref": "#/responses/forbidden"
	//   "404":
	//     "$ref": "#/responses/notFound"
	//   "422":
	//     "$ref": "#/responses/validationError"
	//   "423":
	//     "$ref": "#/responses/repoArchivedError"

	projects.EditProjectColumn(ctx)
}

// DeleteProjectColumn deletes a column, its issues move to the default column
func (Project) DeleteProjectColumn(ctx *context.APIContext) {
	// swagger:operation DELETE /repos/{username}/{reponame}/projects/{project_id}/columns/{column_id} repository repoDeleteProjectColumn
	// ---
	// summary: Delete a project column. Its issues move to the end of the default column, which itself cannot be deleted
	// parameters:
	// - name: username
	//   in: path
	//   description: owner of the repository
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: project_id
	//   in: path
	//   description: id of the project
	//   type: integer
	//   format: int64
	//   required: true
	// - name: column_id
	//   in: path
	//   description: id of the column
	//   type: integer
	//   format: int64
	//   required: true
	// responses:
	//   "204":
	//     "$ref": "#/responses/empty"
	//   "403":
	//     "$ref": "#/responses/forbidden"
	//   "404":
	//     "$ref": "#/responses/notFound"
	//   "422":
	//     "$ref": "#/responses/validationError"
	//   "423":
	//     "$ref": "#/responses/repoArchivedError"

	projects.DeleteProjectColumn(ctx)
}

// MoveProjectColumns reorders the columns of a project
func (Project) MoveProjectColumns(ctx *context.APIContext) {
	// swagger:operation POST /repos/{username}/{reponame}/projects/{project_id}/columns/move repository repoMoveProjectColumns
	// ---
	// summary: Reorder the columns of a project. The list must name every column of the project exactly once
	// consumes:
	// - application/json
	// parameters:
	// - name: username
	//   in: path
	//   description: owner of the repository
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: project_id
	//   in: path
	//   description: id of the project
	//   type: integer
	//   format: int64
	//   required: true
	// - name: body
	//   in: body
	//   required: true
	//   schema:
	//     "$ref": "#/definitions/MoveProjectColumnsOptions"
	// responses:
	//   "204":
	//     "$ref": "#/responses/empty"
	//   "403":
	//     "$ref": "#/responses/forbidden"
	//   "404":
	//     "$ref": "#/responses/notFound"
	//   "422":
	//     "$ref": "#/responses/validationError"
	//   "423":
	//     "$ref": "#/responses/repoArchivedError"

	projects.MoveProjectColumns(ctx)
}

// ListProjectColumnIssues lists the issues of a column in the column's order
func (Project) ListProjectColumnIssues(ctx *context.APIContext) {
	// swagger:operation GET /repos/{username}/{reponame}/projects/{project_id}/columns/{column_id}/issues repository repoListProjectColumnIssues
	// ---
	// summary: List the issues of a project column in the column's order. Issues the caller cannot read are omitted
	// produces:
	// - application/json
	// parameters:
	// - name: username
	//   in: path
	//   description: owner of the repository
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: project_id
	//   in: path
	//   description: id of the project
	//   type: integer
	//   format: int64
	//   required: true
	// - name: column_id
	//   in: path
	//   description: id of the column
	//   type: integer
	//   format: int64
	//   required: true
	// - name: page
	//   in: query
	//   description: page number of results to return (1-based)
	//   type: integer
	// - name: limit
	//   in: query
	//   description: page size of results
	//   type: integer
	// responses:
	//   "200":
	//     "$ref": "#/responses/ProjectIssueList"
	//   "403":
	//     "$ref": "#/responses/forbidden"
	//   "404":
	//     "$ref": "#/responses/notFound"

	projects.ListProjectColumnIssues(ctx)
}

// MoveProjectColumnIssues puts issues of the project into a column, in the given order
func (Project) MoveProjectColumnIssues(ctx *context.APIContext) {
	// swagger:operation POST /repos/{username}/{reponame}/projects/{project_id}/columns/{column_id}/issues/move repository repoMoveProjectColumnIssues
	// ---
	// summary: Put issues of the project into a column. The named issues come first, in the given order; the other issues of the column follow in their previous relative order
	// consumes:
	// - application/json
	// parameters:
	// - name: username
	//   in: path
	//   description: owner of the repository
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: project_id
	//   in: path
	//   description: id of the project
	//   type: integer
	//   format: int64
	//   required: true
	// - name: column_id
	//   in: path
	//   description: id of the column
	//   type: integer
	//   format: int64
	//   required: true
	// - name: body
	//   in: body
	//   required: true
	//   schema:
	//     "$ref": "#/definitions/MoveProjectColumnIssuesOptions"
	// responses:
	//   "204":
	//     "$ref": "#/responses/empty"
	//   "403":
	//     "$ref": "#/responses/forbidden"
	//   "404":
	//     "$ref": "#/responses/notFound"
	//   "422":
	//     "$ref": "#/responses/validationError"
	//   "423":
	//     "$ref": "#/responses/repoArchivedError"

	projects.MoveProjectColumnIssues(ctx)
}

// DeleteProjectColumnIssue takes an issue off the project, the issue itself stays
func (Project) DeleteProjectColumnIssue(ctx *context.APIContext) {
	// swagger:operation DELETE /repos/{username}/{reponame}/projects/{project_id}/columns/{column_id}/issues/{issue_id} repository repoDeleteProjectColumnIssue
	// ---
	// summary: Take an issue off a project. The issue itself is not deleted
	// parameters:
	// - name: username
	//   in: path
	//   description: owner of the repository
	//   type: string
	//   required: true
	// - name: reponame
	//   in: path
	//   description: name of the repository
	//   type: string
	//   required: true
	// - name: project_id
	//   in: path
	//   description: id of the project
	//   type: integer
	//   format: int64
	//   required: true
	// - name: column_id
	//   in: path
	//   description: id of the column
	//   type: integer
	//   format: int64
	//   required: true
	// - name: issue_id
	//   in: path
	//   description: id of the project issue, the field id of an entry in the list of the column (not the id or number of the issue)
	//   type: integer
	//   format: int64
	//   required: true
	// responses:
	//   "204":
	//     "$ref": "#/responses/empty"
	//   "403":
	//     "$ref": "#/responses/forbidden"
	//   "404":
	//     "$ref": "#/responses/notFound"
	//   "422":
	//     "$ref": "#/responses/validationError"
	//   "423":
	//     "$ref": "#/responses/repoArchivedError"

	projects.DeleteProjectColumnIssue(ctx)
}

var _ context.ProjectAPI = new(Project)

// Project implements context.ProjectAPI
type Project struct{}

// NewProject creates a new ProjectAPI service
func NewProjectAPI() context.ProjectAPI {
	return Project{}
}

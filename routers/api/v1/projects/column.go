// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package projects

import (
	"errors"
	"net/http"

	"forgejo.org/models/db"
	issues_model "forgejo.org/models/issues"
	access_model "forgejo.org/models/perm/access"
	project_model "forgejo.org/models/project"
	"forgejo.org/modules/container"
	project_module "forgejo.org/modules/project"
	api "forgejo.org/modules/structs"
	"forgejo.org/modules/util"
	"forgejo.org/modules/validation"
	"forgejo.org/modules/web"
	"forgejo.org/routers/api/v1/utils"
	"forgejo.org/services/context"
	"forgejo.org/services/convert"
	project_service "forgejo.org/services/project"
)

// getProjectFromPath returns the project named by the path, only if it belongs
// to the user, organization or repository that the path names. It writes the
// error response and returns nil otherwise.
func getProjectFromPath(ctx *context.APIContext) *project_model.Project {
	ownerType := ctx.Project().APIOwnerType

	var project *project_model.Project
	var err error
	if ownerType == project_module.APIOwnerTypeRepository {
		project, err = project_service.GetProjectByIDForOwner(ctx, ctx.Project().ProjectID, 0, ctx.Repository())
	} else {
		// like the neighbouring project routes, a user's projects are reachable by that user only
		if ownerType == project_module.APIOwnerTypeIndividual && (ctx.Doer() == nil || ctx.Doer().ID != ctx.User().ID) {
			ctx.NotFound()
			return nil
		}
		project, err = project_service.GetProjectByIDForOwner(ctx, ctx.Project().ProjectID, ctx.User().ID, nil)
	}
	if err != nil {
		if project_model.IsErrProjectNotExist(err) || project_module.IsErrMismatchedOwner(err) {
			ctx.NotFound("GetProjectByIDForOwner", err)
		} else {
			ctx.ServerError("GetProjectByIDForOwner", err)
		}
		return nil
	}
	// /users/{org} must not reach organization projects, which have other permissions
	if project.Type != ownerType.ToOwnerType() {
		ctx.NotFound()
		return nil
	}
	return project
}

// getProjectForWrite is getProjectFromPath for requests that change the board.
// Like the web UI, it refuses archived repositories and allows closed projects.
func getProjectForWrite(ctx *context.APIContext) *project_model.Project {
	project := getProjectFromPath(ctx)
	if project == nil {
		return nil
	}
	if ctx.Project().APIOwnerType == project_module.APIOwnerTypeRepository && ctx.Repository().IsArchived {
		ctx.Error(http.StatusLocked, "RepoArchived", "the repository is archived")
		return nil
	}
	return project
}

// getColumnFromPath returns the column named by the path, only if it belongs to
// the project. It writes the error response and returns nil otherwise.
func getColumnFromPath(ctx *context.APIContext, project *project_model.Project) *project_model.Column {
	column, err := project_service.GetValidProjectColumnByID(ctx, project.ID, ctx.Project().ProjectColumnID)
	if err != nil {
		// column ID 0 is ErrNotValid, a column of another project is ErrMismatchedID
		if project_module.IsErrMismatchedID(err) || validation.IsErrNotValid(err) || project_model.IsErrProjectColumnNotExist(err) {
			ctx.NotFound("GetValidProjectColumnByID", err)
		} else {
			ctx.ServerError("GetValidProjectColumnByID", err)
		}
		return nil
	}
	return column
}

func findColumns(ctx *context.APIContext, projectID int64) ([]*project_model.Column, error) {
	return db.Find[project_model.Column](ctx, project_model.FindColumnOptions{
		ListOptions: db.ListOptionsAll,
		ProjectID:   projectID,
	})
}

func isValidColumnColor(color string) bool {
	return color == "" || project_model.ColumnColorPattern.MatchString(color)
}

// ListProjectColumns lists the columns of a project in board order
func ListProjectColumns(ctx *context.APIContext) {
	project := getProjectFromPath(ctx)
	if project == nil {
		return
	}
	columns, err := findColumns(ctx, project.ID)
	if err != nil {
		ctx.ServerError("findColumns", err)
		return
	}
	ctx.SetTotalCountHeader(int64(len(columns)))
	ctx.JSON(http.StatusOK, convert.ToAPIProjectColumnList(columns))
}

// CreateProjectColumn adds a column at the end of the board
func CreateProjectColumn(ctx *context.APIContext) {
	form := web.GetForm(ctx).(*api.CreateProjectColumnOptions)
	project := getProjectForWrite(ctx)
	if project == nil {
		return
	}
	if !isValidColumnColor(form.Color) {
		ctx.Error(http.StatusUnprocessableEntity, "Invalid Arguments", "color must be of the form #rrggbb")
		return
	}

	column := &project_model.Column{
		ProjectID: project.ID,
		Title:     form.Title,
		Color:     form.Color,
		CreatorID: ctx.Doer().ID,
	}
	if err := project_service.CreateColumnInProject(ctx, column); err != nil {
		if errors.Is(err, project_model.ErrColumnLimitReached) {
			ctx.Error(http.StatusUnprocessableEntity, "Invalid Arguments", err)
		} else {
			ctx.ServerError("CreateColumnInProject", err)
		}
		return
	}
	ctx.JSON(http.StatusCreated, convert.ToAPIProjectColumn(column))
}

// EditProjectColumn updates the title or color of a column
func EditProjectColumn(ctx *context.APIContext) {
	form := web.GetForm(ctx).(*api.EditProjectColumnOptions)
	project := getProjectForWrite(ctx)
	if project == nil {
		return
	}
	column := getColumnFromPath(ctx, project)
	if column == nil {
		return
	}

	if form.Title != nil {
		if *form.Title == "" || len([]rune(*form.Title)) > 100 {
			ctx.Error(http.StatusUnprocessableEntity, "Invalid Arguments", "title must have 1 to 100 characters")
			return
		}
		column.Title = *form.Title
	}
	if form.Color != nil {
		if !isValidColumnColor(*form.Color) {
			ctx.Error(http.StatusUnprocessableEntity, "Invalid Arguments", "color must be of the form #rrggbb")
			return
		}
		column.Color = *form.Color
	}

	if err := project_service.EditColumnInProject(ctx, column); err != nil {
		ctx.ServerError("EditColumnInProject", err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

// DeleteProjectColumn deletes a column, its issues move to the default column
func DeleteProjectColumn(ctx *context.APIContext) {
	project := getProjectForWrite(ctx)
	if project == nil {
		return
	}
	column := getColumnFromPath(ctx, project)
	if column == nil {
		return
	}
	if column.Default {
		ctx.Error(http.StatusUnprocessableEntity, "Invalid Arguments", "the default column cannot be deleted")
		return
	}
	if err := project_service.DeleteColumnInProject(ctx, column.ID); err != nil {
		ctx.ServerError("DeleteColumnInProject", err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

// MoveProjectColumns reorders the columns of a project
func MoveProjectColumns(ctx *context.APIContext) {
	form := web.GetForm(ctx).(*api.MoveProjectColumnsOptions)
	project := getProjectForWrite(ctx)
	if project == nil {
		return
	}

	columns, err := findColumns(ctx, project.ID)
	if err != nil {
		ctx.ServerError("findColumns", err)
		return
	}
	remaining := make(container.Set[int64], len(columns))
	for _, column := range columns {
		remaining.Add(column.ID)
	}
	sortedColumnIDs := make(map[int64]int64, len(form.ColumnIDs))
	for i, id := range form.ColumnIDs {
		// Remove is false for a foreign, unknown or repeated id
		if !remaining.Remove(id) {
			ctx.Error(http.StatusUnprocessableEntity, "Invalid Arguments", "column_ids must name every column of the project exactly once")
			return
		}
		sortedColumnIDs[int64(i)] = id
	}
	if len(remaining) != 0 {
		ctx.Error(http.StatusUnprocessableEntity, "Invalid Arguments", "column_ids must name every column of the project exactly once")
		return
	}

	if err := project_model.MoveColumnsOnProject(ctx, project.ID, sortedColumnIDs); err != nil {
		ctx.ServerError("MoveColumnsOnProject", err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

// filterAccessibleProjectIssues keeps, in order, the entries whose issue is in
// the scope of the project and can be read by the doer with the current token.
// An organization or user project holds issues of many repositories.
func filterAccessibleProjectIssues(ctx *context.APIContext, project *project_model.Project, projectIssues []*project_model.ProjectIssue) ([]*project_model.ProjectIssue, error) {
	if len(projectIssues) == 0 {
		return projectIssues, nil
	}
	issueIDs := make([]int64, len(projectIssues))
	for i, projectIssue := range projectIssues {
		issueIDs[i] = projectIssue.IssueID
	}
	issues, _, err := project_service.GetIssues(ctx, issueIDs)
	if err != nil {
		return nil, err
	}
	if _, err := issues.LoadRepositories(ctx); err != nil {
		return nil, err
	}

	permissions := make(map[int64]access_model.Permission)
	accessible := make(container.Set[int64], len(issues))
	for _, issue := range issues {
		if project.Type == project_module.TypeRepository {
			if issue.RepoID != project.RepoID {
				continue
			}
		} else if issue.Repo.OwnerID != project.OwnerID {
			continue
		}
		permission, ok := permissions[issue.RepoID]
		if !ok {
			permission, err = access_model.GetUserRepoPermissionWithReducer(ctx, issue.Repo, ctx.Doer(), ctx.Reducer())
			if err != nil {
				return nil, err
			}
			permissions[issue.RepoID] = permission
		}
		if permission.CanReadIssuesOrPulls(issue.IsPull) {
			accessible.Add(issue.ID)
		}
	}

	result := make([]*project_model.ProjectIssue, 0, len(projectIssues))
	for _, projectIssue := range projectIssues {
		if accessible.Contains(projectIssue.IssueID) {
			result = append(result, projectIssue)
		}
	}
	return result, nil
}

// ListProjectColumnIssues lists the issues of a column in the column's order
func ListProjectColumnIssues(ctx *context.APIContext) {
	project := getProjectFromPath(ctx)
	if project == nil {
		return
	}
	column := getColumnFromPath(ctx, project)
	if column == nil {
		return
	}

	projectIssues, err := db.Find[project_model.ProjectIssue](ctx, project_model.FindProjectIssueOptions{
		ListOptions:     db.ListOptionsAll,
		ProjectID:       project.ID,
		ProjectColumnID: column.ID,
	})
	if err != nil {
		ctx.ServerError("Find ProjectIssue", err)
		return
	}
	// filter before paginating, so that pages and the total count only know of accessible issues
	projectIssues, err = filterAccessibleProjectIssues(ctx, project, projectIssues)
	if err != nil {
		ctx.ServerError("filterAccessibleProjectIssues", err)
		return
	}

	listOptions := utils.GetListOptions(ctx)
	total := len(projectIssues)
	// PaginateSlice returns everything for page 0 and overflows for a huge page
	pageNumber := min(max(listOptions.Page, 1), total+1)
	page := util.PaginateSlice(projectIssues, pageNumber, listOptions.PageSize).([]*project_model.ProjectIssue)

	ctx.SetLinkHeader(total, listOptions.PageSize)
	ctx.SetTotalCountHeader(int64(total))
	ctx.JSON(http.StatusOK, convert.ToProjectIssueList(page))
}

// MoveProjectColumnIssues puts issues of the project into a column. The named
// issues come first, in the given order. The other issues of the column follow
// them in their previous relative order.
func MoveProjectColumnIssues(ctx *context.APIContext) {
	form := web.GetForm(ctx).(*api.MoveProjectColumnIssuesOptions)
	project := getProjectForWrite(ctx)
	if project == nil {
		return
	}
	column := getColumnFromPath(ctx, project)
	if column == nil {
		return
	}

	// the Required binding lets an empty list through
	if len(form.IssueIDs) == 0 {
		ctx.Error(http.StatusUnprocessableEntity, "Invalid Arguments", "issue_ids must not be empty")
		return
	}
	sortedIssueIDs := make(map[int64]int64, len(form.IssueIDs))
	seen := make(container.Set[int64], len(form.IssueIDs))
	for i, id := range form.IssueIDs {
		if !seen.Add(id) {
			ctx.Error(http.StatusUnprocessableEntity, "Invalid Arguments", "issue_ids must not repeat an id")
			return
		}
		sortedIssueIDs[int64(i)] = id
	}

	projectIssues, err := db.Find[project_model.ProjectIssue](ctx, project_model.FindProjectIssueOptions{
		ListOptions: db.ListOptionsAll,
		ProjectID:   project.ID,
	})
	if err != nil {
		ctx.ServerError("Find ProjectIssue", err)
		return
	}
	named := make([]*project_model.ProjectIssue, 0, len(form.IssueIDs))
	for _, projectIssue := range projectIssues {
		if seen.Contains(projectIssue.IssueID) {
			named = append(named, projectIssue)
		}
	}
	named, err = filterAccessibleProjectIssues(ctx, project, named)
	if err != nil {
		ctx.ServerError("filterAccessibleProjectIssues", err)
		return
	}
	// one message for unknown, foreign and hidden issues: do not reveal which it is
	if len(named) != len(form.IssueIDs) {
		ctx.Error(http.StatusUnprocessableEntity, "Invalid Arguments", "every issue must be an accessible issue of the project")
		return
	}

	if err := project_model.MoveIssuesOnProjectColumn(ctx, column, sortedIssueIDs); err != nil {
		ctx.ServerError("MoveIssuesOnProjectColumn", err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

// DeleteProjectColumnIssue takes an issue off the project. The path names the
// entry of the project (the id of a ProjectIssue), not the id of the issue.
func DeleteProjectColumnIssue(ctx *context.APIContext) {
	project := getProjectForWrite(ctx)
	if project == nil {
		return
	}
	column := getColumnFromPath(ctx, project)
	if column == nil {
		return
	}

	projectIssue, err := project_service.GetValidProjectIssueByID(ctx, project.ID, column.ID, ctx.Project().ProjectIssueID)
	if err != nil {
		if project_model.IsErrProjectIssueNotExist(err) || project_module.IsErrMismatchedID(err) {
			// do not reveal whether the entry exists elsewhere
			ctx.NotFound()
		} else if validation.IsErrNotValid(err) {
			ctx.Error(http.StatusUnprocessableEntity, "Invalid Arguments", err)
		} else {
			ctx.ServerError("GetValidProjectIssueByID", err)
		}
		return
	}

	issue, err := issues_model.GetIssueByID(ctx, projectIssue.IssueID)
	if err != nil {
		if issues_model.IsErrIssueNotExist(err) {
			ctx.NotFound()
		} else {
			ctx.ServerError("GetIssueByID", err)
		}
		return
	}
	if err := issue.LoadRepo(ctx); err != nil {
		ctx.ServerError("LoadRepo", err)
		return
	}
	// like adding an issue to a project, taking it off needs write access to the issue
	permission, err := access_model.GetUserRepoPermissionWithReducer(ctx, issue.Repo, ctx.Doer(), ctx.Reducer())
	if err != nil {
		ctx.ServerError("GetUserRepoPermissionWithReducer", err)
		return
	}
	if !permission.CanWriteIssuesOrPulls(issue.IsPull) {
		ctx.NotFound()
		return
	}

	if err := issues_model.RemoveProjectIssue(ctx, issue, ctx.Doer(), projectIssue); err != nil {
		if project_model.IsErrProjectIssueNotExist(err) {
			ctx.NotFound()
		} else {
			ctx.ServerError("RemoveProjectIssue", err)
		}
		return
	}
	ctx.Status(http.StatusNoContent)
}

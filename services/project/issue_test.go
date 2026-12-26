// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package project

import (
	"testing"

	issues_model "forgejo.org/models/issues"
	project_model "forgejo.org/models/project"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	project_module "forgejo.org/modules/project"
	"forgejo.org/modules/validation"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetValidProjectIssueByID(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	projectIssue, err := GetValidProjectIssueByID(t.Context(), 1, 1, 1)
	require.NoError(t, err)
	assert.Equal(t, int64(1), projectIssue.IssueID)

	_, err = GetValidProjectIssueByID(t.Context(), 1, 1, 0)
	assert.True(t, validation.IsErrNotValid(err))
	_, err = GetValidProjectIssueByID(t.Context(), 1, 1, 99999)
	assert.True(t, project_model.IsErrProjectIssueNotExist(err))
	// only the project, then only the column differs
	_, err = GetValidProjectIssueByID(t.Context(), 2, 1, 1)
	assert.True(t, project_module.IsErrMismatchedID(err), "other project: %v", err)
	_, err = GetValidProjectIssueByID(t.Context(), 1, 2, 1)
	assert.True(t, project_module.IsErrMismatchedID(err), "other column: %v", err)
}

// An issue reassigned after its entry was read must stay where it now is.
func TestRemoveProjectIssueReassigned(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	doer := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: ownerID})
	issue := unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: 1})
	stale := unittest.AssertExistsAndLoadBean(t, &project_model.ProjectIssue{ID: 1, IssueID: issue.ID})

	other := &project_model.Project{Title: "other", RepoID: issue.RepoID, Type: project_module.TypeRepository, CreatorID: doer.ID}
	require.NoError(t, CreateProject(t.Context(), other))
	_, err := CreateIssueInProject(t.Context(), issue, doer, other.ID, 0)
	require.NoError(t, err)
	comments := unittest.GetCount(t, &issues_model.Comment{IssueID: issue.ID})

	err = issues_model.RemoveProjectIssue(t.Context(), issue, doer, stale)
	assert.True(t, project_model.IsErrProjectIssueNotExist(err), "stale entry: %v", err)
	current := unittest.AssertExistsAndLoadBean(t, &project_model.ProjectIssue{IssueID: issue.ID})
	assert.Equal(t, other.ID, current.ProjectID)
	assert.Equal(t, comments, unittest.GetCount(t, &issues_model.Comment{IssueID: issue.ID}))

	require.NoError(t, issues_model.RemoveProjectIssue(t.Context(), issue, doer, current))
	unittest.AssertNotExistsBean(t, &project_model.ProjectIssue{IssueID: issue.ID})
	assert.Equal(t, comments+1, unittest.GetCount(t, &issues_model.Comment{IssueID: issue.ID}))
}

// Moving an issue to another column keeps its entry, so only the column tells that the path is stale.
func TestRemoveProjectIssueMovedColumn(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	doer := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: ownerID})
	issue := unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: 1})
	stale := unittest.AssertExistsAndLoadBean(t, &project_model.ProjectIssue{ID: 1, IssueID: issue.ID, ProjectColumnID: 1})
	column := unittest.AssertExistsAndLoadBean(t, &project_model.Column{ID: 2, ProjectID: stale.ProjectID})
	require.NoError(t, project_model.MoveIssuesOnProjectColumn(t.Context(), column, map[int64]int64{0: issue.ID}))
	unittest.AssertExistsAndLoadBean(t, &project_model.ProjectIssue{ID: stale.ID, ProjectColumnID: column.ID})
	comments := unittest.GetCount(t, &issues_model.Comment{IssueID: issue.ID})

	err := issues_model.RemoveProjectIssue(t.Context(), issue, doer, stale)
	assert.True(t, project_model.IsErrProjectIssueNotExist(err), "moved entry: %v", err)
	unittest.AssertExistsAndLoadBean(t, &project_model.ProjectIssue{ID: stale.ID, ProjectColumnID: column.ID})
	assert.Equal(t, comments, unittest.GetCount(t, &issues_model.Comment{IssueID: issue.ID}))
}

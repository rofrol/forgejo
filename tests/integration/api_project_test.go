// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"cmp"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/db"
	issues_model "forgejo.org/models/issues"
	"forgejo.org/models/organization"
	"forgejo.org/models/perm"
	project_model "forgejo.org/models/project"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unit"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	project_module "forgejo.org/modules/project"
	api "forgejo.org/modules/structs"
	"forgejo.org/services/convert"
	"forgejo.org/tests"
	"forgejo.org/tests/forgery"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type runOpts struct {
	token         string
	owner         *user_model.User
	repo          *repo_model.Repository
	projectID     int64
	shouldSucceed bool
	ownerType     project_module.APIOwnerType
}

func getProjectAPIBaseString(opts *runOpts) string {
	var projectAPIBaseString string
	switch opts.ownerType {
	case project_module.APIOwnerTypeIndividual:
		projectAPIBaseString = "/api/v1/users/" + opts.owner.LowerName
	case project_module.APIOwnerTypeOrganization:
		projectAPIBaseString = "/api/v1/orgs/" + opts.owner.LowerName
	case project_module.APIOwnerTypeRepository:
		projectAPIBaseString = "/api/v1/repos/" + opts.owner.LowerName + "/" + opts.repo.LowerName
	}
	return projectAPIBaseString
}

// createProject creates a project.
func createProject(t *testing.T, runOpts *runOpts, projectName string) api.Project {
	var project api.Project
	endpoint := getProjectAPIBaseString(runOpts) + "/projects"
	resp := jsonRequestWithAuth(t, runOpts.token, "POST", endpoint, http.StatusCreated,
		&api.CreateOrUpdateProjectOptions{
			Title:        projectName,
			Description:  projectName,
			TemplateType: project_module.APITemplateTypeNone.String(),
			CardType:     project_module.APICardTypeTextOnly.String(),
		},
	)
	DecodeJSON(t, resp, &project)
	return project
}

func getProject(t *testing.T, token, projectAPIBaseString string, pID int64, status int) *httptest.ResponseRecorder {
	return projectsIDEndpoint(t, token, "GET", projectAPIBaseString, pID, status)
}

func deleteProject(t *testing.T, token, projectAPIBaseString string, pID int64, status int) *httptest.ResponseRecorder {
	return projectsIDEndpoint(t, token, "DELETE", projectAPIBaseString, pID, status)
}

func projectsIDEndpoint(t *testing.T, token, method, projectAPIBaseString string, pID int64, status int) *httptest.ResponseRecorder {
	projectAPIString := fmt.Sprintf("%v/projects/%v", projectAPIBaseString, pID)
	return requestWithAuth(t, token, method, projectAPIString, status)
}

// createProjectIssue creates an issue.
func createProjectIssue(t *testing.T, runOpts *runOpts, columnID int64, issueName string) api.ProjectIssue {
	// create issue
	issue := forgery.CreateIssue(t, runOpts.owner, runOpts.repo, issueName, issueName)

	// create project issue
	var projectIssue api.ProjectIssue
	endpoint := getProjectAPIBaseString(runOpts) + fmt.Sprintf("/projects/%d/columns/%d/issues", runOpts.projectID, columnID)
	if columnID == 0 {
		endpoint = getProjectAPIBaseString(runOpts) + fmt.Sprintf("/projects/%d/issues", runOpts.projectID)
	}
	resp := jsonRequestWithAuth(t, runOpts.token, "POST", endpoint,
		http.StatusCreated,
		&api.CreateProjectIssueOptions{
			IssueID: issue.ID,
		},
	)
	DecodeJSON(t, resp, &projectIssue)
	return projectIssue
}

func requestWithAuth(
	t *testing.T,
	token, method, endpoint string,
	status int,
) *httptest.ResponseRecorder {
	req := NewRequest(t, method, endpoint).AddTokenAuth(token)
	return MakeRequest(t, req, status)
}

func jsonRequestWithAuth(t *testing.T, token, method, endpoint string, statusCode int, opts any) *httptest.ResponseRecorder {
	req := NewRequestWithJSON(
		t, method,
		endpoint,
		&opts,
	).AddTokenAuth(token)
	resp := MakeRequest(t, req, statusCode)
	return resp
}

// TestProjectAPIListProjectsPagination tests ListProjects in the Project API
// with pagination.
func TestProjectAPIListProjectsPagination(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	err := unittest.PrepareTestDatabase()
	require.NoError(t, err)

	// user and token, repo
	user := forgery.CreateUser(t, nil)
	session := loginUser(t, user.Name)
	token := getTokenForLoggedInUser(t, session, auth_model.AccessTokenScopeWriteProject)
	repo := forgery.CreateRepository(t, user, nil)

	// create projects
	numProjects := 100
	projects := []*api.Project{}
	for range numProjects {
		projects = append(projects, convert.ToAPIProject(forgery.CreateProject(t, repo, nil)))
	}

	// list projects
	limit := 10   // maximum number of entries in api call response
	numCalls := 0 // number of performed api calls
	gotProjects := []*api.Project{}
	for i := range numProjects {
		var projResp []*api.Project
		resp := requestWithAuth(
			t, token, "GET",
			fmt.Sprintf(
				"/api/v1/repos/%v/%v/projects?page=%d&limit=%d",
				user.Name,
				repo.Name,
				i+1,
				limit,
			),
			http.StatusOK,
		)
		DecodeJSON(t, resp, &projResp)
		numCalls++

		assert.Equal(t, strconv.Itoa(numProjects), resp.Result().Header.Get("X-Total-Count"))
		assert.NotEmpty(t, resp.Result().Header.Get("Link"))
		gotProjects = append(gotProjects, projResp...)

		if len(gotProjects) == numProjects {
			break
		}
	}
	assert.Len(t, gotProjects, numProjects)
	projSort := func(a, b *api.Project) int {
		return cmp.Compare(a.ID, b.ID)
	}
	slices.SortFunc(projects, projSort)
	slices.SortFunc(gotProjects, projSort)
	assert.Equal(t, projects, gotProjects)
	assert.Equal(t, numProjects/limit, numCalls)
}

func TestProjectAPIGetProject(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	err := unittest.PrepareTestDatabase()
	require.NoError(t, err)

	// user
	user := forgery.CreateUser(t, nil)
	userSession := loginUser(t, user.Name)
	userWriteToken := getTokenForLoggedInUser(t, userSession,
		auth_model.AccessTokenScopeWriteProject,
	)
	userReadToken := getTokenForLoggedInUser(t, userSession,
		auth_model.AccessTokenScopeReadProject,
	)
	userRepo := forgery.CreateRepository(t, user, nil)
	userRepo2 := forgery.CreateRepository(t, user, nil)
	userOrg := forgery.CreateOrganisation(t, user, nil)
	userOrgRepo := forgery.CreateRepository(t, userOrg.AsUser(), nil)

	// other user
	other := forgery.CreateUser(t, nil)
	otherSession := loginUser(t, other.Name)
	otherReadToken := getTokenForLoggedInUser(t, otherSession,
		auth_model.AccessTokenScopeWriteProject,
	)
	otherRepo := forgery.CreateRepository(t, other, nil)
	otherOrg := forgery.CreateOrganisation(t, other, nil)
	otherOrgRepo := forgery.CreateRepository(t, otherOrg.AsUser(), nil)

	// projects for user
	userProject := createProject(t, &runOpts{
		token:     userWriteToken,
		owner:     user,
		ownerType: project_module.APIOwnerTypeIndividual,
	}, "User Project")
	orgProject := createProject(t, &runOpts{
		token:     userWriteToken,
		owner:     userOrg.AsUser(),
		ownerType: project_module.APIOwnerTypeOrganization,
	}, "Org Project")
	repoProject := createProject(t, &runOpts{
		token:     userWriteToken,
		owner:     user,
		repo:      userRepo,
		ownerType: project_module.APIOwnerTypeRepository,
	}, "Repo Project")

	// test gets
	for _, tt := range []struct {
		name    string
		baseURL string
		token   string
		project api.Project
		status  int
	}{
		// user project, user
		{
			"user project, get by user",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			userReadToken,
			userProject,
			http.StatusOK,
		},
		{
			"user project, get by user, write token",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			userWriteToken,
			userProject,
			http.StatusOK,
		},
		{
			"user project, get by user, via org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userReadToken,
			userProject,
			http.StatusNotFound,
		},
		{
			"user project, get by user, via repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userReadToken,
			userProject,
			http.StatusNotFound,
		},

		// user project, other
		{
			"user project, get by other",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			otherReadToken,
			userProject,
			http.StatusNotFound,
		},
		{
			"user project, get by other, via other's user endpoint",
			fmt.Sprintf("/api/v1/users/%s", other.Name),
			otherReadToken,
			userProject,
			http.StatusNotFound,
		},
		{
			"user project, get by other, via other's org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", otherOrg.Name),
			otherReadToken,
			userProject,
			http.StatusNotFound,
		},
		{
			"user project, get by other, via other's org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", otherOrg.Name, otherOrgRepo.Name),
			otherReadToken,
			userProject,
			http.StatusNotFound,
		},

		// org project, user
		{
			"org project, get by user",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userReadToken,
			orgProject,
			http.StatusOK,
		},
		{
			"org project, get by user, via user endpoint",
			fmt.Sprintf("/api/v1/users/%s/%s", user.Name, userRepo.Name),
			userReadToken,
			orgProject,
			http.StatusNotFound,
		},
		{
			"org project, get by user, via repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userReadToken,
			orgProject,
			http.StatusNotFound,
		},

		// org project, other
		{
			"org project, get by other",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			otherReadToken,
			orgProject,
			http.StatusOK,
		},
		{
			"org project, get by other, via other's user endpoint",
			fmt.Sprintf("/api/v1/users/%s", other.Name),
			otherReadToken,
			orgProject,
			http.StatusNotFound,
		},
		{
			"org project, get by other, via other's org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", otherOrg.Name),
			otherReadToken,
			orgProject,
			http.StatusNotFound,
		},
		{
			"org project, get by other, via other's org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", otherOrg.Name, otherOrgRepo.Name),
			otherReadToken,
			orgProject,
			http.StatusNotFound,
		},

		// repo project, user
		{
			"repo project, get by user",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userReadToken,
			repoProject,
			http.StatusOK,
		},
		{
			"repo project, get by user, via wrong repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo2.Name),
			userReadToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, get by user, via user endpoint",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			userReadToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, get by user, via org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userReadToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, get by user, via org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", userOrg.Name, userOrgRepo.Name),
			userReadToken,
			repoProject,
			http.StatusNotFound,
		},

		// repo project, other
		{
			"repo project, get by other",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			otherReadToken,
			repoProject,
			http.StatusOK,
		},
		{
			"repo project, get by other, via other's repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", other.Name, otherRepo.Name),
			otherReadToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, get by other, via other's user endpoint",
			fmt.Sprintf("/api/v1/users/%s", other.Name),
			otherReadToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, get by other, via other's org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", otherOrg.Name),
			otherReadToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, get by other, via other's org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", otherOrg.Name, otherOrgRepo.Name),
			otherReadToken,
			repoProject,
			http.StatusNotFound,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			// get project
			endpoint := fmt.Sprintf("%s/projects/%d",
				tt.baseURL, tt.project.ID)
			resp := requestWithAuth(t, tt.token, "GET", endpoint, tt.status)
			if tt.status == http.StatusOK {
				var proj api.Project
				DecodeJSON(t, resp, &proj)
				assert.Equal(t, tt.project, proj)
			}
		})
	}
}

func TestProjectAPIDeleteProject(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	err := unittest.PrepareTestDatabase()
	require.NoError(t, err)

	// user
	user := forgery.CreateUser(t, nil)
	userSession := loginUser(t, user.Name)
	userWriteToken := getTokenForLoggedInUser(t, userSession,
		auth_model.AccessTokenScopeWriteProject,
	)
	userReadToken := getTokenForLoggedInUser(t, userSession,
		auth_model.AccessTokenScopeReadProject,
	)
	userRepo := forgery.CreateRepository(t, user, nil)
	userRepo2 := forgery.CreateRepository(t, user, nil)
	userOrg := forgery.CreateOrganisation(t, user, nil)
	userOrgRepo := forgery.CreateRepository(t, userOrg.AsUser(), nil)

	// other user
	other := forgery.CreateUser(t, nil)
	otherSession := loginUser(t, other.Name)
	otherWriteToken := getTokenForLoggedInUser(t, otherSession,
		auth_model.AccessTokenScopeWriteProject,
	)
	otherRepo := forgery.CreateRepository(t, other, nil)
	otherOrg := forgery.CreateOrganisation(t, other, nil)
	otherOrgRepo := forgery.CreateRepository(t, otherOrg.AsUser(), nil)

	// projects for user
	userProject := createProject(t, &runOpts{
		token:     userWriteToken,
		owner:     user,
		ownerType: project_module.APIOwnerTypeIndividual,
	}, "User Project")
	orgProject := createProject(t, &runOpts{
		token:     userWriteToken,
		owner:     userOrg.AsUser(),
		ownerType: project_module.APIOwnerTypeOrganization,
	}, "User Project")
	repoProject := createProject(t, &runOpts{
		token:     userWriteToken,
		owner:     user,
		repo:      userRepo,
		ownerType: project_module.APIOwnerTypeRepository,
	}, "Repo Project")

	// test failing deletes
	for _, tt := range []struct {
		name    string
		baseURL string
		token   string
		project api.Project
		status  int
	}{
		// user project, right user
		{
			"user project, delete by user, read token",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			userReadToken,
			userProject,
			http.StatusForbidden,
		},
		{
			"user project, delete by user, via org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userWriteToken,
			userProject,
			http.StatusNotFound,
		},
		{
			"user project, delete by user, via repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userWriteToken,
			userProject,
			http.StatusNotFound,
		},

		// user project, wrong user
		{
			"user project, delete by other",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			otherWriteToken,
			userProject,
			http.StatusForbidden,
		},
		{
			"user project, delete by other, via other's user endpoint",
			fmt.Sprintf("/api/v1/users/%s", other.Name),
			otherWriteToken,
			userProject,
			http.StatusNotFound,
		},
		{
			"user project, delete by other, via other's org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", otherOrg.Name),
			otherWriteToken,
			userProject,
			http.StatusNotFound,
		},
		{
			"user project, delete by other, via other's org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", otherOrg.Name, otherOrgRepo.Name),
			otherWriteToken,
			userProject,
			http.StatusNotFound,
		},

		// org project, right user
		{
			"org project, delete by user, read token",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userReadToken,
			orgProject,
			http.StatusForbidden,
		},
		{
			"org project, delete by user, via user endpoint",
			fmt.Sprintf("/api/v1/users/%s/%s", user.Name, userRepo.Name),
			userWriteToken,
			orgProject,
			http.StatusNotFound,
		},
		{
			"org project, delete by user, via repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userWriteToken,
			orgProject,
			http.StatusNotFound,
		},

		// org project, wrong user
		{
			"org project, delete by other",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			otherWriteToken,
			orgProject,
			http.StatusForbidden,
		},
		{
			"org project, delete by other, via other's user endpoint",
			fmt.Sprintf("/api/v1/users/%s", other.Name),
			otherWriteToken,
			orgProject,
			http.StatusNotFound,
		},
		{
			"org project, delete by other, via other's org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", otherOrg.Name),
			otherWriteToken,
			orgProject,
			http.StatusNotFound,
		},
		{
			"org project, delete by other, via other's org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", otherOrg.Name, otherOrgRepo.Name),
			otherWriteToken,
			orgProject,
			http.StatusNotFound,
		},

		// repo project, right user
		{
			"repo project, delete by user, read token",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userReadToken,
			repoProject,
			http.StatusForbidden,
		},
		{
			"repo project, delete by user, via wrong repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo2.Name),
			userWriteToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, delete by user, via user endpoint",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			userWriteToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, delete by user, via org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userWriteToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, delete by user, via org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", userOrg.Name, userOrgRepo.Name),
			userWriteToken,
			repoProject,
			http.StatusNotFound,
		},

		// repo project, wrong user
		{
			"repo project, delete by other",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			otherWriteToken,
			repoProject,
			http.StatusForbidden,
		},
		{
			"repo project, delete by other, via other's repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", other.Name, otherRepo.Name),
			otherWriteToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, delete by other, via other's user endpoint",
			fmt.Sprintf("/api/v1/users/%s", other.Name),
			otherWriteToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, delete by other, via other's org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", otherOrg.Name),
			otherWriteToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, delete by other, via other's org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", otherOrg.Name, otherOrgRepo.Name),
			otherWriteToken,
			repoProject,
			http.StatusNotFound,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			// delete project
			endpoint := fmt.Sprintf("%s/projects/%d", tt.baseURL, tt.project.ID)
			requestWithAuth(t, tt.token, "DELETE", endpoint, tt.status)
			unittest.AssertExistsIf(t, true, &project_model.Project{
				ID: tt.project.ID,
			})
		})
	}

	// test successful deletes
	for _, tt := range []struct {
		name    string
		baseURL string
		token   string
		project api.Project
	}{
		{
			"user project",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			userWriteToken,
			userProject,
		},
		{
			"org project",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userWriteToken,
			orgProject,
		},
		{
			"repo project",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userWriteToken,
			repoProject,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			// delete project
			endpoint := fmt.Sprintf("%s/projects/%d", tt.baseURL, tt.project.ID)
			requestWithAuth(t, tt.token, "DELETE", endpoint, http.StatusNoContent)
			unittest.AssertExistsIf(t, false, &project_model.Project{
				ID: tt.project.ID,
			})
		})
	}
}

func TestProjectAPIListProjectIssues(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	err := unittest.PrepareTestDatabase()
	require.NoError(t, err)

	// user
	user := forgery.CreateUser(t, nil)
	userSession := loginUser(t, user.Name)
	userWriteToken := getTokenForLoggedInUser(t, userSession,
		auth_model.AccessTokenScopeWriteProject,
	)
	userReadToken := getTokenForLoggedInUser(t, userSession,
		auth_model.AccessTokenScopeReadProject,
	)
	userRepo := forgery.CreateRepository(t, user, nil)
	userRepo2 := forgery.CreateRepository(t, user, nil)
	userOrg := forgery.CreateOrganisation(t, user, nil)
	userOrgRepo := forgery.CreateRepository(t, userOrg.AsUser(), nil)

	// other user
	other := forgery.CreateUser(t, nil)
	otherSession := loginUser(t, other.Name)
	otherReadToken := getTokenForLoggedInUser(t, otherSession,
		auth_model.AccessTokenScopeReadProject,
	)
	otherRepo := forgery.CreateRepository(t, other, nil)
	otherOrg := forgery.CreateOrganisation(t, other, nil)
	otherOrgRepo := forgery.CreateRepository(t, otherOrg.AsUser(), nil)

	// projects for user
	userProject := createProject(t, &runOpts{
		token:     userWriteToken,
		owner:     user,
		ownerType: project_module.APIOwnerTypeIndividual,
	}, "User Project")
	orgProject := createProject(t, &runOpts{
		token:     userWriteToken,
		owner:     userOrg.AsUser(),
		ownerType: project_module.APIOwnerTypeOrganization,
	}, "User Project")
	repoProject := createProject(t, &runOpts{
		token:     userWriteToken,
		owner:     user,
		repo:      userRepo,
		ownerType: project_module.APIOwnerTypeRepository,
	}, "Repo Project")

	// test lists
	for _, tt := range []struct {
		name    string
		baseURL string
		token   string
		project api.Project
		status  int
	}{
		// user project, user
		{
			"user project, list by user, read token",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			userReadToken,
			userProject,
			http.StatusOK,
		},
		{
			"user project, list by user, write token",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			userWriteToken,
			userProject,
			http.StatusOK,
		},
		{
			"user project, list by user, via org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userReadToken,
			userProject,
			http.StatusNotFound,
		},
		{
			"user project, list by user, via repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userReadToken,
			userProject,
			http.StatusNotFound,
		},

		// user project, other
		{
			"user project, list by other",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			otherReadToken,
			userProject,
			http.StatusNotFound,
		},
		{
			"user project, list by other, via other's user endpoint",
			fmt.Sprintf("/api/v1/users/%s", other.Name),
			otherReadToken,
			userProject,
			http.StatusNotFound,
		},
		{
			"user project, list by other, via other's org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", otherOrg.Name),
			otherReadToken,
			userProject,
			http.StatusNotFound,
		},
		{
			"user project, list by other, via other's org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", otherOrg.Name, otherOrgRepo.Name),
			otherReadToken,
			userProject,
			http.StatusNotFound,
		},

		// org project, user
		{
			"org project, list by user, read token",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userReadToken,
			orgProject,
			http.StatusOK,
		},
		{
			"org project, list by user, write token",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userWriteToken,
			orgProject,
			http.StatusOK,
		},
		{
			"org project, list by user, via user endpoint",
			fmt.Sprintf("/api/v1/users/%s/%s", user.Name, userRepo.Name),
			userReadToken,
			orgProject,
			http.StatusNotFound,
		},
		{
			"org project, list by user, via repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userReadToken,
			orgProject,
			http.StatusNotFound,
		},

		// org project, other
		{
			"org project, list by other",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			otherReadToken,
			orgProject,
			http.StatusOK,
		},
		{
			"org project, list by other, via other's user endpoint",
			fmt.Sprintf("/api/v1/users/%s", other.Name),
			otherReadToken,
			orgProject,
			http.StatusNotFound,
		},
		{
			"org project, list by other, via other's org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", otherOrg.Name),
			otherReadToken,
			orgProject,
			http.StatusNotFound,
		},
		{
			"org project, list by other, via other's org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", otherOrg.Name, otherOrgRepo.Name),
			otherReadToken,
			orgProject,
			http.StatusNotFound,
		},

		// repo project, user
		{
			"repo project, list by user, read token",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userReadToken,
			repoProject,
			http.StatusOK,
		},
		{
			"repo project, list by user, write token",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userWriteToken,
			repoProject,
			http.StatusOK,
		},
		{
			"repo project, list by user, via wrong repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo2.Name),
			userReadToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, list by user, via user endpoint",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			userReadToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, list by user, via org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userReadToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, list by user, via org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", userOrg.Name, userOrgRepo.Name),
			userReadToken,
			repoProject,
			http.StatusNotFound,
		},

		// repo project, other
		{
			"repo project, list by other",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			otherReadToken,
			repoProject,
			http.StatusOK,
		},
		{
			"repo project, list by other, via other's repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", other.Name, otherRepo.Name),
			otherReadToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, list by other, via other's user endpoint",
			fmt.Sprintf("/api/v1/users/%s", other.Name),
			otherReadToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, list by other, via other's org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", otherOrg.Name),
			otherReadToken,
			repoProject,
			http.StatusNotFound,
		},
		{
			"repo project, list by other, via other's org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", otherOrg.Name, otherOrgRepo.Name),
			otherReadToken,
			repoProject,
			http.StatusNotFound,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			// list project issues
			endpoint := fmt.Sprintf("%s/projects/%d/issues", tt.baseURL, tt.project.ID)
			requestWithAuth(t, tt.token, "GET", endpoint, tt.status)
		})
	}
}

func TestProjectAPICreateProjectIssue(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	err := unittest.PrepareTestDatabase()
	require.NoError(t, err)

	// user
	user := forgery.CreateUser(t, nil)
	userSession := loginUser(t, user.Name)
	userWriteToken := getTokenForLoggedInUser(t, userSession,
		auth_model.AccessTokenScopeWriteProject,
	)
	userReadToken := getTokenForLoggedInUser(t, userSession,
		auth_model.AccessTokenScopeReadProject,
	)
	userRepo := forgery.CreateRepository(t, user, nil)
	userRepo2 := forgery.CreateRepository(t, user, nil)
	userOrg := forgery.CreateOrganisation(t, user, nil)
	userOrgRepo := forgery.CreateRepository(t, userOrg.AsUser(), nil)

	// other user
	other := forgery.CreateUser(t, nil)
	otherSession := loginUser(t, other.Name)
	otherWriteToken := getTokenForLoggedInUser(t, otherSession,
		auth_model.AccessTokenScopeWriteProject,
	)
	otherRepo := forgery.CreateRepository(t, other, nil)
	otherOrg := forgery.CreateOrganisation(t, other, nil)
	otherOrgRepo := forgery.CreateRepository(t, otherOrg.AsUser(), nil)

	// projects for user
	userProject := createProject(t, &runOpts{
		token:     userWriteToken,
		owner:     user,
		ownerType: project_module.APIOwnerTypeIndividual,
	}, "User Project")
	orgProject := createProject(t, &runOpts{
		token:     userWriteToken,
		owner:     userOrg.AsUser(),
		ownerType: project_module.APIOwnerTypeOrganization,
	}, "User Project")
	repoProject := createProject(t, &runOpts{
		token:     userWriteToken,
		owner:     user,
		repo:      userRepo,
		ownerType: project_module.APIOwnerTypeRepository,
	}, "Repo Project")

	// issues for user
	repoIssue := forgery.CreateIssue(t, user, userRepo, "repo issue", "repo issue")
	orgRepoIssue := forgery.CreateIssue(t, userOrg.AsUser(), userOrgRepo, "org repo issue", "org repo issue")

	// test creates
	for _, tt := range []struct {
		name    string
		baseURL string
		token   string
		project api.Project
		issue   *issues_model.Issue
		status  int
	}{
		// user project, user
		{
			"user project, create by user, read token",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			userReadToken,
			userProject,
			repoIssue,
			http.StatusForbidden,
		},
		{
			"user project, create by user, via org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userWriteToken,
			userProject,
			repoIssue,
			http.StatusNotFound,
		},
		{
			"user project, create by user, via repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userWriteToken,
			userProject,
			repoIssue,
			http.StatusNotFound,
		},

		// user project, other
		{
			"user project, create by other",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			otherWriteToken,
			userProject,
			repoIssue,
			http.StatusForbidden,
		},
		{
			"user project, create by other, via other's user endpoint",
			fmt.Sprintf("/api/v1/users/%s", other.Name),
			otherWriteToken,
			userProject,
			repoIssue,
			http.StatusNotFound,
		},
		{
			"user project, create by other, via other's org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", otherOrg.Name),
			otherWriteToken,
			userProject,
			repoIssue,
			http.StatusNotFound,
		},
		{
			"user project, create by other, via other's org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", otherOrg.Name, otherOrgRepo.Name),
			otherWriteToken,
			userProject,
			repoIssue,
			http.StatusNotFound,
		},

		// org project, user
		{
			"org project, create by user, read token",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userReadToken,
			orgProject,
			orgRepoIssue,
			http.StatusForbidden,
		},
		{
			"org project, creste by user, via user endpoint",
			fmt.Sprintf("/api/v1/users/%s/%s", user.Name, userRepo.Name),
			userWriteToken,
			orgProject,
			orgRepoIssue,
			http.StatusNotFound,
		},
		{
			"org project, create by user, via repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userWriteToken,
			orgProject,
			orgRepoIssue,
			http.StatusNotFound,
		},

		// org project, other
		{
			"org project, create by other",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			otherWriteToken,
			orgProject,
			orgRepoIssue,
			http.StatusForbidden,
		},
		{
			"org project, create by other, via other's user endpoint",
			fmt.Sprintf("/api/v1/users/%s", other.Name),
			otherWriteToken,
			orgProject,
			orgRepoIssue,
			http.StatusNotFound,
		},
		{
			"org project, create by other, via other's org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", otherOrg.Name),
			otherWriteToken,
			orgProject,
			orgRepoIssue,
			http.StatusNotFound,
		},
		{
			"org project, create by other, via other's org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", otherOrg.Name, otherOrgRepo.Name),
			otherWriteToken,
			orgProject,
			orgRepoIssue,
			http.StatusNotFound,
		},

		// repo project, user
		{
			"repo project, create by user, read token",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userReadToken,
			repoProject,
			repoIssue,
			http.StatusForbidden,
		},
		{
			"repo project, create by user, via wrong repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo2.Name),
			userWriteToken,
			repoProject,
			repoIssue,
			http.StatusNotFound,
		},
		{
			"repo project, create by user, via user endpoint",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			userWriteToken,
			repoProject,
			repoIssue,
			http.StatusNotFound,
		},
		{
			"repo project, create by user, via org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userWriteToken,
			repoProject,
			repoIssue,
			http.StatusNotFound,
		},
		{
			"repo project, create by user, via org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", userOrg.Name, userOrgRepo.Name),
			userWriteToken,
			repoProject,
			repoIssue,
			http.StatusNotFound,
		},

		// repo project, other
		{
			"repo project, create by other",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			otherWriteToken,
			repoProject,
			repoIssue,
			http.StatusForbidden,
		},
		{
			"repo project, create by other, via other's repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", other.Name, otherRepo.Name),
			otherWriteToken,
			repoProject,
			repoIssue,
			http.StatusNotFound,
		},
		{
			"repo project, create by other, via other's user endpoint",
			fmt.Sprintf("/api/v1/users/%s", other.Name),
			otherWriteToken,
			repoProject,
			repoIssue,
			http.StatusNotFound,
		},
		{
			"repo project, create by other, via other's org endpoint",
			fmt.Sprintf("/api/v1/orgs/%s", otherOrg.Name),
			otherWriteToken,
			repoProject,
			repoIssue,
			http.StatusNotFound,
		},
		{
			"repo project, create by other, via other's org repo endpoint",
			fmt.Sprintf("/api/v1/repos/%s/%s", otherOrg.Name, otherOrgRepo.Name),
			otherWriteToken,
			repoProject,
			repoIssue,
			http.StatusNotFound,
		},

		// successful creates
		{
			"user project, create by user, write token",
			fmt.Sprintf("/api/v1/users/%s", user.Name),
			userWriteToken,
			userProject,
			repoIssue,
			http.StatusCreated,
		},
		{
			"org project, create by user, write token",
			fmt.Sprintf("/api/v1/orgs/%s", userOrg.Name),
			userWriteToken,
			orgProject,
			orgRepoIssue,
			http.StatusCreated,
		},
		{
			"repo project, create by user, write token",
			fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
			userWriteToken,
			repoProject,
			repoIssue,
			http.StatusCreated,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			// create project issue
			endpoint := fmt.Sprintf("%s/projects/%d/issues", tt.baseURL, tt.project.ID)
			jsonRequestWithAuth(t, tt.token, "POST", endpoint, tt.status,
				&api.CreateProjectIssueOptions{
					IssueID: tt.issue.ID,
				},
			)
		})
	}
}

// Test the use cases
func TestProjectAPICRUD(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	err := unittest.PrepareTestDatabase()
	require.NoError(t, err)

	// user and token, org, repos
	user := forgery.CreateUser(t, nil)
	session := loginUser(t, user.Name)
	writeToken := getTokenForLoggedInUser(t, session,
		auth_model.AccessTokenScopeWriteProject,
		auth_model.AccessTokenScopeWriteIssue,
	)
	readToken := getTokenForLoggedInUser(t, session,
		auth_model.AccessTokenScopeReadProject,
	)
	org := forgery.CreateOrganisation(t, user, nil)
	userRepo := forgery.CreateRepository(t, user, nil)
	orgRepo := forgery.CreateRepository(t, org.AsUser(), nil)

	isClosed := func(s string) bool {
		if s == "closed" {
			return true
		}
		return false
	}

	for _, tt := range []struct {
		name      string
		owner     *user_model.User
		ownerType project_module.APIOwnerType
		repo      *repo_model.Repository
		baseURL   string
	}{
		{
			name:      "User",
			owner:     user,
			ownerType: project_module.APIOwnerTypeIndividual,
			repo:      userRepo,
			baseURL:   fmt.Sprintf("/api/v1/users/%s", user.Name),
		},
		{
			name:      "Org",
			owner:     org.AsUser(),
			ownerType: project_module.APIOwnerTypeOrganization,
			repo:      orgRepo,
			baseURL:   fmt.Sprintf("/api/v1/orgs/%s", org.Name),
		},
		{
			name:      "User Repo",
			owner:     user,
			ownerType: project_module.APIOwnerTypeRepository,
			repo:      userRepo,
			baseURL:   fmt.Sprintf("/api/v1/repos/%s/%s", user.Name, userRepo.Name),
		},
		{
			name:      "Org Repo",
			owner:     org.AsUser(),
			ownerType: project_module.APIOwnerTypeRepository,
			repo:      orgRepo,
			baseURL:   fmt.Sprintf("/api/v1/repos/%s/%s", org.Name, orgRepo.Name),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			// Create, Get project for an owner
			project := createProject(t, &runOpts{
				token:     writeToken,
				owner:     tt.owner,
				repo:      tt.repo,
				ownerType: tt.ownerType,
			}, "Project 1")

			assert.NotZero(t, project.ID)
			assert.Equal(t, "Project 1", project.Title)
			assert.Equal(t, "Project 1", project.Description)
			if tt.ownerType == project_module.APIOwnerTypeRepository {
				assert.Empty(t, project.OwnerName)
				assert.Equal(t, tt.repo.Name, project.RepoName)
			} else {
				assert.Equal(t, tt.owner.Name, project.OwnerName)
				assert.Empty(t, project.RepoName)
			}
			assert.Equal(t, "open", project.Status)
			assert.Equal(t, project_module.APITemplateTypeNone.String(), project.TemplateType)
			assert.Equal(t, project_module.APICardTypeTextOnly.String(), project.CardType)

			resp := getProject(t, readToken, tt.baseURL, project.ID, http.StatusOK)
			var projResp api.Project
			DecodeJSON(t, resp, &projResp)

			assert.Equal(t, project.ID, projResp.ID)
			assert.Equal(t, project.Title, projResp.Title)
			assert.Equal(t, project.Description, projResp.Description)
			assert.Equal(t, project.OwnerName, projResp.OwnerName)
			assert.Equal(t, project.RepoName, projResp.RepoName)
			assert.Equal(t, project.Status, projResp.Status)
			assert.Equal(t, project.OwnerType, projResp.OwnerType)
			assert.Equal(t, project.TemplateType, projResp.TemplateType)
			assert.Equal(t, project.CardType, projResp.CardType)

			// Add issue to a project, to the default column
			projectIssue1 := createProjectIssue(t,
				&runOpts{
					token:     writeToken,
					owner:     tt.owner,
					repo:      tt.repo,
					projectID: project.ID,
					ownerType: tt.ownerType,
				}, 0, "TestIssue")

			assert.NotZero(t, projectIssue1.ID)
			assert.Equal(t, project.ID, projectIssue1.ProjectID)
			assert.NotNil(t, projectIssue1.Sorting) // Sorting is zero by default, but "NOT NULL" according to DB model

			// Update properties of a project
			t.Run("Update properties of project", func(t *testing.T) {
				defer tests.PrintCurrentTest(t)()

				projOpts := api.CreateOrUpdateProjectOptions{
					Title:       "Project 15",
					Description: "ABC",
					CardType:    project_module.APICardTypeImagesAndText.String(),
					Status:      project.Status,
				}
				endpoint := fmt.Sprintf("%s/projects/%d", tt.baseURL, project.ID)
				jsonRequestWithAuth(t, writeToken, "PATCH", endpoint, http.StatusNoContent, projOpts)
				p := unittest.AssertExistsAndLoadBean(t, &project_model.Project{ID: project.ID})

				assert.Equal(t, projOpts.Title, p.Title)
				assert.Equal(t, projOpts.Description, p.Description)
				assert.Equal(t, projOpts.CardType, p.CardType.ToAPICardType().String())
				assert.Equal(t, isClosed(projOpts.Status), p.IsClosed)
			})

			// Change status of a project (open, closed)
			t.Run("Change status of project", func(t *testing.T) {
				defer tests.PrintCurrentTest(t)()

				// close project
				projOpts := api.CreateOrUpdateProjectOptions{
					Title:       "Project 15",
					Description: "ABC",
					CardType:    project_module.APICardTypeImagesAndText.String(),
					Status:      project_module.APIStatusClosed.String(),
				}
				endpoint := fmt.Sprintf("%s/projects/%d", tt.baseURL, project.ID)
				jsonRequestWithAuth(t, writeToken, "PATCH", endpoint, http.StatusNoContent, projOpts)

				p := unittest.AssertExistsAndLoadBean(t, &project_model.Project{ID: project.ID})
				assert.Equal(t, isClosed(projOpts.Status), p.IsClosed)

				resp := getProject(t, readToken, tt.baseURL, project.ID, http.StatusOK)
				var projResp api.Project
				DecodeJSON(t, resp, &projResp)
				assert.EqualValues(t, project_module.APIStatusClosed, projResp.Status)

				// re-open project
				projOpts.Status = project_module.APIStatusOpen.String()
				jsonRequestWithAuth(t, writeToken, "PATCH", endpoint, http.StatusNoContent, projOpts)

				p = unittest.AssertExistsAndLoadBean(t, &project_model.Project{ID: project.ID})
				assert.Equal(t, isClosed(projOpts.Status), p.IsClosed)
			})

			// List projects
			t.Run("List projects", func(t *testing.T) {
				defer tests.PrintCurrentTest(t)()

				var projResp []*api.Project
				endpoint := tt.baseURL + "/projects"
				resp := requestWithAuth(t, readToken, "GET", endpoint, http.StatusOK)
				DecodeJSON(t, resp, &projResp)

				// there are already some projects in the db for user2
				if !slices.ContainsFunc(projResp, func(p *api.Project) bool {
					return p.ID == project.ID
				}) {
					t.Error("project not in project list")
				}
			})

			// List issues in a project
			t.Run("List issues in a a project", func(t *testing.T) {
				defer tests.PrintCurrentTest(t)()

				var issueResp []*api.ProjectIssue
				endpoint := fmt.Sprintf("%s/projects/%d/issues",
					tt.baseURL, project.ID)
				resp := requestWithAuth(t, readToken, "GET", endpoint, http.StatusOK)
				DecodeJSON(t, resp, &issueResp)

				if !slices.ContainsFunc(issueResp, func(p *api.ProjectIssue) bool {
					return p.ID == projectIssue1.ID
				}) {
					t.Error("project issue not in project issue list")
				}
			})

			// Remove project
			t.Run("Remove project", func(t *testing.T) {
				defer tests.PrintCurrentTest(t)()

				endpoint := fmt.Sprintf("%s/projects/%v",
					tt.baseURL, project.ID)
				requestWithAuth(t, writeToken, "DELETE", endpoint, http.StatusNoContent)

				unittest.AssertNotExistsBean(t, &project_model.Project{
					ID: project.ID,
				})
			})
		})
	}
}

func runProjectWriteActions(t *testing.T, runOpts *runOpts, projectOpts *api.CreateOrUpdateProjectOptions) {
	projectAPIBaseString := getProjectAPIBaseString(runOpts)
	endpoint := projectAPIBaseString + "/projects"
	resp := jsonRequestWithAuth(t, runOpts.token, "POST", endpoint, NoExpectedStatus, projectOpts)
	var proj *api.Project
	if runOpts.shouldSucceed {
		require.Equal(t, http.StatusCreated, resp.Code)
		DecodeJSON(t, resp, &proj)
		assert.Equal(t, projectOpts.Title, proj.Title)
		deleteProject(t, runOpts.token, projectAPIBaseString, proj.ID, http.StatusNoContent)
	} else {
		assert.NotEqual(t, http.StatusCreated, resp.Code)
	}
}

func runProjectReadActions(t *testing.T, opts *runOpts) {
	projectAPIBaseString := getProjectAPIBaseString(opts)
	resp := getProject(t, opts.token, projectAPIBaseString, opts.projectID, NoExpectedStatus)
	if opts.shouldSucceed {
		var proj *api.Project
		assert.Equal(t, http.StatusOK, resp.Code)
		DecodeJSON(t, resp, &proj)
		assert.Equal(t, opts.projectID, proj.ID)
	} else {
		assert.NotEqual(t, http.StatusOK, resp.Code)
	}
}

func TestProjectAPIPermissionHandling(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	err := unittest.PrepareTestDatabase()
	require.NoError(t, err)

	// users and tokens
	user1 := forgery.CreateUser(t, nil)
	user2 := forgery.CreateUser(t, nil)

	user2Session := loginUser(t, user2.Name)
	user2WriteToken := getTokenForLoggedInUser(t,
		user2Session,
		auth_model.AccessTokenScopeWriteProject,
		auth_model.AccessTokenScopeWriteOrganization,
		auth_model.AccessTokenScopeWriteRepository,
		auth_model.AccessTokenScopeWriteUser,
		auth_model.AccessTokenScopeWriteIssue,
	)
	user2ReadToken := getTokenForLoggedInUser(t,
		user2Session,
		auth_model.AccessTokenScopeReadProject,
		auth_model.AccessTokenScopeReadOrganization,
		auth_model.AccessTokenScopeReadRepository,
		auth_model.AccessTokenScopeReadUser,
		auth_model.AccessTokenScopeReadIssue,
	)

	projectOpts := &api.CreateOrUpdateProjectOptions{
		Title:        "Test Project",
		Description:  "Test Project",
		TemplateType: "none",
		CardType:     "text_only",
		Status:       "open",
	}

	t.Run("Private Org where User2 is owner", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		privUser2Org := forgery.CreateOrganisation(t, user2,
			&forgery.CreateOrganisationOptions{
				Visibility: api.VisibleTypePrivate,
			})

		// Run actions
		runOpts := &runOpts{
			token:         user2WriteToken,
			owner:         privUser2Org.AsUser(),
			shouldSucceed: true,
			ownerType:     project_module.APIOwnerTypeOrganization,
		}
		runProjectWriteActions(t, runOpts, projectOpts)
	})

	t.Run("Repo where User2 is owner", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		user2Repo := forgery.CreateRepository(t, user2, nil)

		// Run actions
		runOpts := &runOpts{
			token:         user2WriteToken,
			owner:         user2,
			repo:          user2Repo,
			shouldSucceed: true,
			ownerType:     project_module.APIOwnerTypeRepository,
		}
		runProjectWriteActions(t, runOpts, projectOpts)
	})

	t.Run("Project where User2 is owner", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		// Run actions
		runOpts := &runOpts{
			token:         user2WriteToken,
			owner:         user2,
			shouldSucceed: true,
			ownerType:     project_module.APIOwnerTypeIndividual,
		}
		runProjectWriteActions(t, runOpts, projectOpts)
	})

	t.Run("Private Org where User2 team member with write access", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		// private user1 org with user2 write access
		privUser1Org := forgery.CreateOrganisation(t, user1,
			&forgery.CreateOrganisationOptions{
				Visibility: api.VisibleTypePrivate,
			})

		privOrgTeamOpts := &forgery.CreateTeamOptions{
			Name: "CanWriteProjects",
			Mode: perm.AccessModeWrite,
			Units: []*organization.TeamUnit{
				{
					OrgID:      privUser1Org.ID,
					Type:       unit.TypeProjects,
					AccessMode: perm.AccessModeWrite,
				},
			},
			Members: []*user_model.User{user2},
		}
		forgery.CreateTeam(t, privUser1Org, privOrgTeamOpts)

		// Run actions
		runOpts := &runOpts{
			token:         user2WriteToken,
			owner:         privUser1Org.AsUser(),
			shouldSucceed: true,
			ownerType:     project_module.APIOwnerTypeOrganization,
		}
		runProjectWriteActions(t, runOpts, projectOpts)
	})

	t.Run("Repo where User2 is collaborator with read/write access", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		user1Repo := forgery.CreateRepository(t, user1, &forgery.CreateRepositoryOptions{
			Collaborators: map[*user_model.User]perm.AccessMode{
				user2: perm.AccessModeWrite,
			},
		})

		// Run actions
		runOpts := &runOpts{
			token:         user2WriteToken,
			owner:         user1,
			repo:          user1Repo,
			shouldSucceed: true,
			ownerType:     project_module.APIOwnerTypeRepository,
		}
		runProjectWriteActions(t, runOpts, projectOpts)
	})

	t.Run("Repo where User2 is not owner", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		user1Repo := forgery.CreateRepository(t, user1, nil)
		runOpts := &runOpts{
			token:         user2WriteToken,
			owner:         user1,
			repo:          user1Repo,
			shouldSucceed: false,
			ownerType:     project_module.APIOwnerTypeRepository,
		}
		runProjectWriteActions(t, runOpts, projectOpts)
	})

	t.Run("Repo where User2 is collaborator with read access", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		user1Repo := forgery.CreateRepository(t, user1, &forgery.CreateRepositoryOptions{
			Collaborators: map[*user_model.User]perm.AccessMode{
				user2: perm.AccessModeRead,
			},
		})

		// Run actions
		runOpts := &runOpts{
			token:         user2WriteToken,
			owner:         user1,
			repo:          user1Repo,
			shouldSucceed: false,
			ownerType:     project_module.APIOwnerTypeRepository,
		}
		runProjectWriteActions(t, runOpts, projectOpts)

		user1Project := forgery.CreateProject(t, user1Repo, nil)
		runOpts.projectID = user1Project.ID
		runOpts.token = user2ReadToken
		runOpts.shouldSucceed = true
		runProjectReadActions(t, runOpts)
	})

	t.Run("Private Org where User2 is not member", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		privUser1Org := forgery.CreateOrganisation(t, user1,
			&forgery.CreateOrganisationOptions{
				Visibility: api.VisibleTypePrivate,
			})
		runOpts := &runOpts{
			token:         user2WriteToken,
			owner:         privUser1Org.AsUser(),
			shouldSucceed: false,
			ownerType:     project_module.APIOwnerTypeOrganization,
		}
		runProjectWriteActions(t, runOpts, projectOpts)
		user1Project := forgery.CreateProject(t, privUser1Org, nil)
		runOpts.token = user2ReadToken
		runOpts.projectID = user1Project.ID
		runProjectReadActions(t, runOpts)
	})

	t.Run("Project where User2 is not owner", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		privUser1Org := forgery.CreateOrganisation(t, user1,
			&forgery.CreateOrganisationOptions{
				Visibility: api.VisibleTypePrivate,
			})
		delProj := forgery.CreateProject(t, privUser1Org, nil)
		runOpts := &runOpts{
			token:         user2ReadToken,
			owner:         privUser1Org.AsUser(),
			shouldSucceed: false,
			ownerType:     project_module.APIOwnerTypeOrganization,
		}
		baseString := getProjectAPIBaseString(runOpts)
		deleteProject(t, user2WriteToken, baseString, delProj.ID, http.StatusForbidden)
	})
}

func createProjectColumn(t *testing.T, token, projectEndpoint, title string) api.ProjectColumn {
	t.Helper()
	var column api.ProjectColumn
	resp := jsonRequestWithAuth(t, token, "POST", projectEndpoint+"/columns", http.StatusCreated,
		&api.CreateProjectColumnOptions{Title: title})
	DecodeJSON(t, resp, &column)
	return column
}

func listProjectColumnIDs(t *testing.T, token, projectEndpoint string) []int64 {
	t.Helper()
	var columns []api.ProjectColumn
	DecodeJSON(t, requestWithAuth(t, token, "GET", projectEndpoint+"/columns", http.StatusOK), &columns)
	ids := make([]int64, len(columns))
	for i, column := range columns {
		ids[i] = column.ID
	}
	return ids
}

func listProjectColumnIssueIDs(t *testing.T, token, projectEndpoint string, columnID int64) []int64 {
	t.Helper()
	var projectIssues []api.ProjectIssue
	endpoint := fmt.Sprintf("%s/columns/%d/issues", projectEndpoint, columnID)
	DecodeJSON(t, requestWithAuth(t, token, "GET", endpoint, http.StatusOK), &projectIssues)
	ids := make([]int64, len(projectIssues))
	for i, projectIssue := range projectIssues {
		assert.Equal(t, columnID, projectIssue.ProjectColumnID)
		ids[i] = projectIssue.Issue.ID
	}
	return ids
}

func moveProjectColumnIssues(t *testing.T, token, projectEndpoint string, columnID int64, status int, issueIDs ...int64) {
	t.Helper()
	endpoint := fmt.Sprintf("%s/columns/%d/issues/move", projectEndpoint, columnID)
	jsonRequestWithAuth(t, token, "POST", endpoint, status, &api.MoveProjectColumnIssuesOptions{IssueIDs: issueIDs})
}

// addIssueToProject creates an issue and puts it into the default column of the project.
func addIssueToProject(t *testing.T, token, projectEndpoint string, repo *repo_model.Repository, title string) int64 {
	t.Helper()
	issue := forgery.CreateIssue(t, repo.Owner, repo, title, title)
	jsonRequestWithAuth(t, token, "POST", projectEndpoint+"/issues", http.StatusCreated,
		&api.CreateProjectIssueOptions{IssueID: issue.ID})
	return issue.ID
}

// getProjectIssueID returns the id of the project's entry for the issue.
func getProjectIssueID(t *testing.T, issueID int64) int64 {
	t.Helper()
	return unittest.AssertExistsAndLoadBean(t, &project_model.ProjectIssue{IssueID: issueID}).ID
}

func deleteProjectColumnIssue(t *testing.T, token, projectEndpoint string, columnID, projectIssueID int64, status int) {
	t.Helper()
	requestWithAuth(t, token, "DELETE", fmt.Sprintf("%s/columns/%d/issues/%d", projectEndpoint, columnID, projectIssueID), status)
}

func TestProjectAPIDeleteColumnIssue(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	user := forgery.CreateUser(t, nil)
	token := getTokenForLoggedInUser(t, loginUser(t, user.Name),
		auth_model.AccessTokenScopeWriteProject, auth_model.AccessTokenScopeWriteIssue)
	org := forgery.CreateOrganisation(t, user, nil)
	userRepo := forgery.CreateRepository(t, user, nil)
	orgRepo := forgery.CreateRepository(t, org.AsUser(), nil)
	userRepo.Owner = user
	orgRepo.Owner = org.AsUser()

	for _, opts := range []*runOpts{
		{ownerType: project_module.APIOwnerTypeRepository, owner: user, repo: userRepo},
		{ownerType: project_module.APIOwnerTypeIndividual, owner: user, repo: userRepo},
		{ownerType: project_module.APIOwnerTypeOrganization, owner: org.AsUser(), repo: orgRepo},
	} {
		t.Run(opts.ownerType.String(), func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()
			opts.token = token
			project := createProject(t, opts, "queue")
			endpoint := fmt.Sprintf("%s/projects/%d", getProjectAPIBaseString(opts), project.ID)
			a := createProjectColumn(t, token, endpoint, "a")
			b := createProjectColumn(t, token, endpoint, "b")
			one := addIssueToProject(t, token, endpoint, opts.repo, "one")
			two := addIssueToProject(t, token, endpoint, opts.repo, "two")
			three := addIssueToProject(t, token, endpoint, opts.repo, "three")
			moveProjectColumnIssues(t, token, endpoint, b.ID, http.StatusNoContent, three)
			issueBefore := unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: one})
			// a client learns the id of the entry from the list
			var listed []api.ProjectIssue
			DecodeJSON(t, requestWithAuth(t, token, "GET", fmt.Sprintf("%s/columns/%d/issues", endpoint, a.ID), http.StatusOK), &listed)
			require.Len(t, listed, 2)
			require.Equal(t, one, listed[0].Issue.ID)
			projectIssueID := listed[0].ID

			// the column in the path must hold the issue, and an entry has an id
			deleteProjectColumnIssue(t, token, endpoint, b.ID, projectIssueID, http.StatusNotFound)
			deleteProjectColumnIssue(t, token, endpoint, a.ID, 0, http.StatusUnprocessableEntity)
			assert.Equal(t, []int64{one, two}, listProjectColumnIssueIDs(t, token, endpoint, a.ID))

			deleteProjectColumnIssue(t, token, endpoint, a.ID, projectIssueID, http.StatusNoContent)

			assert.Equal(t, []int64{two}, listProjectColumnIssueIDs(t, token, endpoint, a.ID))
			assert.Equal(t, []int64{three}, listProjectColumnIssueIDs(t, token, endpoint, b.ID))
			unittest.AssertNotExistsBean(t, &project_model.ProjectIssue{IssueID: one})
			issueAfter := unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: one})
			assert.Equal(t, issueBefore.Title, issueAfter.Title)
			assert.Equal(t, issueBefore.IsClosed, issueAfter.IsClosed)
			comment := unittest.AssertExistsAndLoadBean(t, &issues_model.Comment{IssueID: one, Type: issues_model.CommentTypeProject, OldProjectID: project.ID})
			assert.Equal(t, user.ID, comment.PosterID)
			assert.Zero(t, comment.ProjectID)
			assert.Equal(t, []int64{a.ID, b.ID}, listProjectColumnIDs(t, token, endpoint))
			getProject(t, token, getProjectAPIBaseString(opts), project.ID, http.StatusOK)

			// it is gone
			deleteProjectColumnIssue(t, token, endpoint, a.ID, projectIssueID, http.StatusNotFound)
		})
	}

	// the caller may write everything here, so only the ownership of the entry can refuse
	t.Run("issue of another repository of the same owner", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		otherRepo := forgery.CreateRepository(t, user, nil)
		otherRepo.Owner = user
		opts := &runOpts{ownerType: project_module.APIOwnerTypeRepository, owner: user, repo: userRepo, token: token}
		otherOpts := &runOpts{ownerType: project_module.APIOwnerTypeRepository, owner: user, repo: otherRepo, token: token}
		endpoint := fmt.Sprintf("%s/projects/%d", getProjectAPIBaseString(opts), createProject(t, opts, "mine").ID)
		otherEndpoint := fmt.Sprintf("%s/projects/%d", getProjectAPIBaseString(otherOpts), createProject(t, otherOpts, "other").ID)
		column := createProjectColumn(t, token, endpoint, "a")
		otherColumn := createProjectColumn(t, token, otherEndpoint, "a")
		otherIssue := addIssueToProject(t, token, otherEndpoint, otherRepo, "other")

		deleteProjectColumnIssue(t, token, endpoint, column.ID, getProjectIssueID(t, otherIssue), http.StatusNotFound)
		deleteProjectColumnIssue(t, token, endpoint, otherColumn.ID, getProjectIssueID(t, otherIssue), http.StatusNotFound)
		assert.Equal(t, []int64{otherIssue}, listProjectColumnIssueIDs(t, token, otherEndpoint, otherColumn.ID))
	})

	t.Run("issue the caller can read but not write", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		member := forgery.CreateUser(t, nil)
		team := forgery.CreateTeam(t, org, &forgery.CreateTeamOptions{Mode: perm.AccessModeWrite, Members: []*user_model.User{member}})
		// the team gets access to repositories created after it
		teamRepo := forgery.CreateRepository(t, org.AsUser(), nil)
		teamRepo.Owner = org.AsUser()
		setIssuesAccess := func(mode perm.AccessMode) {
			_, err := db.GetEngine(t.Context()).Where("team_id=? AND type=?", team.ID, unit.TypeIssues).
				Cols("access_mode").Update(&organization.TeamUnit{AccessMode: mode})
			require.NoError(t, err)
		}
		memberToken := getTokenForLoggedInUser(t, loginUser(t, member.Name), auth_model.AccessTokenScopeWriteProject)
		opts := &runOpts{ownerType: project_module.APIOwnerTypeOrganization, owner: org.AsUser(), token: token}
		endpoint := fmt.Sprintf("%s/projects/%d", getProjectAPIBaseString(opts), createProject(t, opts, "team").ID)
		column := createProjectColumn(t, token, endpoint, "a")
		issue := addIssueToProject(t, token, endpoint, teamRepo, "one")

		setIssuesAccess(perm.AccessModeRead)
		assert.Equal(t, []int64{issue}, listProjectColumnIssueIDs(t, memberToken, endpoint, column.ID))
		deleteProjectColumnIssue(t, memberToken, endpoint, column.ID, getProjectIssueID(t, issue), http.StatusNotFound)
		assert.Equal(t, []int64{issue}, listProjectColumnIssueIDs(t, token, endpoint, column.ID))
		setIssuesAccess(perm.AccessModeWrite)
		deleteProjectColumnIssue(t, memberToken, endpoint, column.ID, getProjectIssueID(t, issue), http.StatusNoContent)
	})

	t.Run("issue the token cannot see", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		publicOnlyToken := getTokenForLoggedInUser(t, loginUser(t, user.Name),
			auth_model.AccessTokenScopeWriteProject, auth_model.AccessTokenScopePublicOnly)
		private := forgery.CreateRepository(t, user, &forgery.CreateRepositoryOptions{IsPrivate: true})
		private.Owner = user
		opts := &runOpts{ownerType: project_module.APIOwnerTypeIndividual, owner: user, token: token}
		project := createProject(t, opts, "mixed")
		endpoint := fmt.Sprintf("%s/projects/%d", getProjectAPIBaseString(opts), project.ID)
		column := createProjectColumn(t, token, endpoint, "a")
		secret := addIssueToProject(t, token, endpoint, private, "secret")

		deleteProjectColumnIssue(t, publicOnlyToken, endpoint, column.ID, getProjectIssueID(t, secret), http.StatusNotFound)
		assert.Equal(t, []int64{secret}, listProjectColumnIssueIDs(t, token, endpoint, column.ID))
	})
}

func TestProjectAPIColumnsAndOrder(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	user := forgery.CreateUser(t, nil)
	session := loginUser(t, user.Name)
	token := getTokenForLoggedInUser(t, session,
		auth_model.AccessTokenScopeWriteProject, auth_model.AccessTokenScopeWriteIssue)
	org := forgery.CreateOrganisation(t, user, nil)
	userRepo := forgery.CreateRepository(t, user, nil)
	orgRepo := forgery.CreateRepository(t, org.AsUser(), nil)
	userRepo.Owner = user
	orgRepo.Owner = org.AsUser()

	for _, opts := range []*runOpts{
		{ownerType: project_module.APIOwnerTypeRepository, owner: user, repo: userRepo},
		{ownerType: project_module.APIOwnerTypeIndividual, owner: user, repo: userRepo},
		{ownerType: project_module.APIOwnerTypeOrganization, owner: org.AsUser(), repo: orgRepo},
	} {
		t.Run(opts.ownerType.String(), func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()
			opts.token = token
			project := createProject(t, opts, "queue")
			endpoint := fmt.Sprintf("%s/projects/%d", getProjectAPIBaseString(opts), project.ID)

			assert.Empty(t, listProjectColumnIDs(t, token, endpoint))
			a := createProjectColumn(t, token, endpoint, "a")
			b := createProjectColumn(t, token, endpoint, "b")
			c := createProjectColumn(t, token, endpoint, "c")
			assert.True(t, a.Default)
			assert.False(t, b.Default)
			assert.Equal(t, []int64{a.ID, b.ID, c.ID}, listProjectColumnIDs(t, token, endpoint))

			// edit changes only the fields that are present
			columnEndpoint := fmt.Sprintf("%s/columns/%d", endpoint, b.ID)
			title, color := "renamed", "#123abc"
			jsonRequestWithAuth(t, token, "PATCH", columnEndpoint, http.StatusNoContent, &api.EditProjectColumnOptions{Color: &color})
			jsonRequestWithAuth(t, token, "PATCH", columnEndpoint, http.StatusNoContent, &api.EditProjectColumnOptions{Title: &title})
			column := unittest.AssertExistsAndLoadBean(t, &project_model.Column{ID: b.ID})
			assert.Equal(t, title, column.Title)
			assert.Equal(t, color, column.Color)
			empty, bad := "", "red"
			jsonRequestWithAuth(t, token, "PATCH", columnEndpoint, http.StatusUnprocessableEntity, &api.EditProjectColumnOptions{Title: &empty})
			jsonRequestWithAuth(t, token, "PATCH", columnEndpoint, http.StatusUnprocessableEntity, &api.EditProjectColumnOptions{Color: &bad})
			jsonRequestWithAuth(t, token, "POST", endpoint+"/columns", http.StatusUnprocessableEntity, &api.CreateProjectColumnOptions{Title: "x", Color: bad})
			jsonRequestWithAuth(t, token, "POST", endpoint+"/columns", http.StatusUnprocessableEntity, &api.CreateProjectColumnOptions{})

			// reorder columns
			move := func(status int, ids ...int64) {
				jsonRequestWithAuth(t, token, "POST", endpoint+"/columns/move", status, &api.MoveProjectColumnsOptions{ColumnIDs: ids})
			}
			move(http.StatusNoContent, c.ID, a.ID, b.ID)
			move(http.StatusUnprocessableEntity, a.ID, b.ID)
			move(http.StatusUnprocessableEntity, a.ID, b.ID, b.ID)
			move(http.StatusUnprocessableEntity, a.ID, b.ID, c.ID, c.ID)
			assert.Equal(t, []int64{c.ID, a.ID, b.ID}, listProjectColumnIDs(t, token, endpoint))

			// order of issues
			one := addIssueToProject(t, token, endpoint, opts.repo, "one")
			two := addIssueToProject(t, token, endpoint, opts.repo, "two")
			three := addIssueToProject(t, token, endpoint, opts.repo, "three")
			four := addIssueToProject(t, token, endpoint, opts.repo, "four")
			assert.Equal(t, []int64{one, two, three, four}, listProjectColumnIssueIDs(t, token, endpoint, a.ID))

			moveProjectColumnIssues(t, token, endpoint, a.ID, http.StatusNoContent, four, two, one, three)
			assert.Equal(t, []int64{four, two, one, three}, listProjectColumnIssueIDs(t, token, endpoint, a.ID))
			// named issues come first, the others keep their relative order
			moveProjectColumnIssues(t, token, endpoint, a.ID, http.StatusNoContent, three, one)
			assert.Equal(t, []int64{three, one, four, two}, listProjectColumnIssueIDs(t, token, endpoint, a.ID))
			// between columns
			moveProjectColumnIssues(t, token, endpoint, b.ID, http.StatusNoContent, two, three)
			assert.Equal(t, []int64{one, four}, listProjectColumnIssueIDs(t, token, endpoint, a.ID))
			assert.Equal(t, []int64{two, three}, listProjectColumnIssueIDs(t, token, endpoint, b.ID))
			moveProjectColumnIssues(t, token, endpoint, b.ID, http.StatusNoContent, four)
			assert.Equal(t, []int64{four, two, three}, listProjectColumnIssueIDs(t, token, endpoint, b.ID))
			moveProjectColumnIssues(t, token, endpoint, b.ID, http.StatusUnprocessableEntity, two, two)
			moveProjectColumnIssues(t, token, endpoint, b.ID, http.StatusUnprocessableEntity)
			moveProjectColumnIssues(t, token, endpoint, b.ID, http.StatusUnprocessableEntity, []int64{}...)

			// without a page the first page is returned, a page past the end is empty
			for query, expected := range map[string]int{"limit=2": 2, "limit=2&page=9223372036854775807": 0} {
				resp := requestWithAuth(t, token, "GET", fmt.Sprintf("%s/columns/%d/issues?%s", endpoint, b.ID, query), http.StatusOK)
				var page []api.ProjectIssue
				DecodeJSON(t, resp, &page)
				assert.Len(t, page, expected, query)
			}

			// pagination follows the column order
			resp := requestWithAuth(t, token, "GET", fmt.Sprintf("%s/columns/%d/issues?limit=2&page=2", endpoint, b.ID), http.StatusOK)
			var page []api.ProjectIssue
			DecodeJSON(t, resp, &page)
			assert.Equal(t, "3", resp.Header().Get("X-Total-Count"))
			require.Len(t, page, 1)
			assert.Equal(t, three, page[0].Issue.ID)

			// deleting a column appends its issues to the default column
			requestWithAuth(t, token, "DELETE", fmt.Sprintf("%s/columns/%d", endpoint, a.ID), http.StatusUnprocessableEntity)
			requestWithAuth(t, token, "DELETE", columnEndpoint, http.StatusNoContent)
			assert.Equal(t, []int64{one, four, two, three}, listProjectColumnIssueIDs(t, token, endpoint, a.ID))
			assert.Equal(t, []int64{c.ID, a.ID}, listProjectColumnIDs(t, token, endpoint))

			// the web UI allows changing the board of a closed project, so does the API
			jsonRequestWithAuth(t, token, "PATCH", endpoint, http.StatusNoContent, &api.CreateOrUpdateProjectOptions{Status: "closed"})
			moveProjectColumnIssues(t, token, endpoint, a.ID, http.StatusNoContent, three)

			// column limit
			for i := len(listProjectColumnIDs(t, token, endpoint)); i < 20; i++ {
				createProjectColumn(t, token, endpoint, "more")
			}
			jsonRequestWithAuth(t, token, "POST", endpoint+"/columns", http.StatusUnprocessableEntity, &api.CreateProjectColumnOptions{Title: "too many"})
		})
	}
}

func TestProjectAPIColumnsForeignIDs(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	user := forgery.CreateUser(t, nil)
	token := getTokenForLoggedInUser(t, loginUser(t, user.Name),
		auth_model.AccessTokenScopeWriteProject, auth_model.AccessTokenScopeWriteIssue)
	other := forgery.CreateUser(t, nil)
	otherToken := getTokenForLoggedInUser(t, loginUser(t, other.Name),
		auth_model.AccessTokenScopeWriteProject, auth_model.AccessTokenScopeWriteIssue)

	repo := forgery.CreateRepository(t, user, nil)
	otherRepo := forgery.CreateRepository(t, other, nil)
	repo.Owner, otherRepo.Owner = user, other

	opts := &runOpts{ownerType: project_module.APIOwnerTypeRepository, owner: user, repo: repo, token: token}
	otherOpts := &runOpts{ownerType: project_module.APIOwnerTypeRepository, owner: other, repo: otherRepo, token: otherToken}
	base, otherBase := getProjectAPIBaseString(opts), getProjectAPIBaseString(otherOpts)
	project := createProject(t, opts, "mine")
	otherProject := createProject(t, otherOpts, "theirs")
	endpoint := fmt.Sprintf("%s/projects/%d", base, project.ID)
	otherEndpoint := fmt.Sprintf("%s/projects/%d", otherBase, otherProject.ID)

	column := createProjectColumn(t, token, endpoint, "mine")
	otherColumn := createProjectColumn(t, otherToken, otherEndpoint, "theirs default")
	otherSecond := createProjectColumn(t, otherToken, otherEndpoint, "theirs second")
	issue := addIssueToProject(t, token, endpoint, repo, "mine")
	otherIssue := addIssueToProject(t, otherToken, otherEndpoint, otherRepo, "theirs")
	loose := forgery.CreateIssue(t, user, repo, "not in a project", "x")

	title := "hijacked"
	t.Run("project of another repository", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		foreign := fmt.Sprintf("%s/projects/%d", base, otherProject.ID)
		requestWithAuth(t, token, "GET", foreign+"/columns", http.StatusNotFound)
		jsonRequestWithAuth(t, token, "POST", foreign+"/columns", http.StatusNotFound, &api.CreateProjectColumnOptions{Title: title})
		jsonRequestWithAuth(t, token, "POST", foreign+"/columns/move", http.StatusNotFound,
			&api.MoveProjectColumnsOptions{ColumnIDs: []int64{otherSecond.ID, otherColumn.ID}})
		jsonRequestWithAuth(t, token, "PATCH", fmt.Sprintf("%s/columns/%d", foreign, otherSecond.ID), http.StatusNotFound,
			&api.EditProjectColumnOptions{Title: &title})
		requestWithAuth(t, token, "DELETE", fmt.Sprintf("%s/columns/%d", foreign, otherSecond.ID), http.StatusNotFound)
		requestWithAuth(t, token, "GET", fmt.Sprintf("%s/columns/%d/issues", foreign, otherColumn.ID), http.StatusNotFound)
		moveProjectColumnIssues(t, token, foreign, otherSecond.ID, http.StatusNotFound, otherIssue)
		deleteProjectColumnIssue(t, token, foreign, otherColumn.ID, getProjectIssueID(t, otherIssue), http.StatusNotFound)
	})

	t.Run("column of another project", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		foreign := fmt.Sprintf("%s/columns/%d", endpoint, otherSecond.ID)
		jsonRequestWithAuth(t, token, "PATCH", foreign, http.StatusNotFound, &api.EditProjectColumnOptions{Title: &title})
		requestWithAuth(t, token, "DELETE", foreign, http.StatusNotFound)
		requestWithAuth(t, token, "GET", foreign+"/issues", http.StatusNotFound)
		moveProjectColumnIssues(t, token, endpoint, otherSecond.ID, http.StatusNotFound, issue)
		deleteProjectColumnIssue(t, token, endpoint, otherColumn.ID, getProjectIssueID(t, otherIssue), http.StatusNotFound)
		deleteProjectColumnIssue(t, token, endpoint, otherColumn.ID, getProjectIssueID(t, issue), http.StatusNotFound)
		jsonRequestWithAuth(t, token, "POST", endpoint+"/columns/move", http.StatusUnprocessableEntity,
			&api.MoveProjectColumnsOptions{ColumnIDs: []int64{otherSecond.ID}})
	})

	t.Run("issue of another project or none", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		moveProjectColumnIssues(t, token, endpoint, column.ID, http.StatusUnprocessableEntity, issue, otherIssue)
		moveProjectColumnIssues(t, token, endpoint, column.ID, http.StatusUnprocessableEntity, loose.ID)
		moveProjectColumnIssues(t, token, endpoint, column.ID, http.StatusUnprocessableEntity, 999999)
		deleteProjectColumnIssue(t, token, endpoint, column.ID, getProjectIssueID(t, otherIssue), http.StatusNotFound)
		deleteProjectColumnIssue(t, token, endpoint, column.ID, 999999, http.StatusNotFound)
	})

	t.Run("project of another user through the own path", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		mine := createProject(t, &runOpts{ownerType: project_module.APIOwnerTypeIndividual, owner: user, token: token}, "user project")
		foreign := fmt.Sprintf("/api/v1/users/%s/projects/%d", other.Name, mine.ID)
		requestWithAuth(t, token, "GET", foreign+"/columns", http.StatusNotFound)
		jsonRequestWithAuth(t, otherToken, "POST", foreign+"/columns", http.StatusNotFound, &api.CreateProjectColumnOptions{Title: title})
		// a repository project is not a user project
		requestWithAuth(t, token, "GET", fmt.Sprintf("/api/v1/users/%s/projects/%d/columns", user.Name, project.ID), http.StatusNotFound)
	})

	// nothing changed
	stored := unittest.AssertExistsAndLoadBean(t, &project_model.Column{ID: otherSecond.ID})
	assert.Equal(t, "theirs second", stored.Title)
	assert.Equal(t, []int64{otherColumn.ID, otherSecond.ID}, listProjectColumnIDs(t, otherToken, otherEndpoint))
	assert.Equal(t, []int64{otherIssue}, listProjectColumnIssueIDs(t, otherToken, otherEndpoint, otherColumn.ID))
	assert.Equal(t, []int64{issue}, listProjectColumnIssueIDs(t, token, endpoint, column.ID))
	unittest.AssertNotExistsBean(t, &project_model.ProjectIssue{IssueID: loose.ID})
}

func TestProjectAPIColumnsPermissions(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	owner := forgery.CreateUser(t, nil)
	ownerSession := loginUser(t, owner.Name)
	token := getTokenForLoggedInUser(t, ownerSession,
		auth_model.AccessTokenScopeWriteProject, auth_model.AccessTokenScopeWriteIssue)
	readScopeToken := getTokenForLoggedInUser(t, ownerSession, auth_model.AccessTokenScopeReadProject)
	noScopeToken := getTokenForLoggedInUser(t, ownerSession, auth_model.AccessTokenScopeReadUser)
	publicOnlyToken := getTokenForLoggedInUser(t, ownerSession,
		auth_model.AccessTokenScopeWriteProject, auth_model.AccessTokenScopePublicOnly)
	reader := forgery.CreateUser(t, nil)
	readerToken := getTokenForLoggedInUser(t, loginUser(t, reader.Name), auth_model.AccessTokenScopeWriteProject)

	// assertWritesRefused tries every route that changes the board
	assertWritesRefused := func(t *testing.T, token, endpoint string, column api.ProjectColumn, issueID int64, status int) {
		t.Helper()
		title := "changed"
		columnEndpoint := fmt.Sprintf("%s/columns/%d", endpoint, column.ID)
		jsonRequestWithAuth(t, token, "POST", endpoint+"/columns", status, &api.CreateProjectColumnOptions{Title: title})
		jsonRequestWithAuth(t, token, "PATCH", columnEndpoint, status, &api.EditProjectColumnOptions{Title: &title})
		requestWithAuth(t, token, "DELETE", columnEndpoint, status)
		jsonRequestWithAuth(t, token, "POST", endpoint+"/columns/move", status, &api.MoveProjectColumnsOptions{ColumnIDs: []int64{column.ID}})
		moveProjectColumnIssues(t, token, endpoint, column.ID, status, issueID)
		deleteProjectColumnIssue(t, token, endpoint, column.ID, getProjectIssueID(t, issueID), status)
	}

	t.Run("repository", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		repo := forgery.CreateRepository(t, owner, &forgery.CreateRepositoryOptions{
			Collaborators: map[*user_model.User]perm.AccessMode{reader: perm.AccessModeRead},
		})
		repo.Owner = owner
		opts := &runOpts{ownerType: project_module.APIOwnerTypeRepository, owner: owner, repo: repo, token: token}
		project := createProject(t, opts, "queue")
		endpoint := fmt.Sprintf("%s/projects/%d", getProjectAPIBaseString(opts), project.ID)
		column := createProjectColumn(t, token, endpoint, "a")
		issue := addIssueToProject(t, token, endpoint, repo, "one")

		assert.Equal(t, []int64{column.ID}, listProjectColumnIDs(t, readerToken, endpoint))
		assert.Equal(t, []int64{issue}, listProjectColumnIssueIDs(t, readScopeToken, endpoint, column.ID))
		assertWritesRefused(t, readerToken, endpoint, column, issue, http.StatusForbidden)
		assertWritesRefused(t, readScopeToken, endpoint, column, issue, http.StatusForbidden)
		assertWritesRefused(t, "", endpoint, column, issue, http.StatusUnauthorized)
		requestWithAuth(t, noScopeToken, "GET", endpoint+"/columns", http.StatusForbidden)

		archived := true
		repoToken := getTokenForLoggedInUser(t, ownerSession, auth_model.AccessTokenScopeWriteRepository)
		jsonRequestWithAuth(t, repoToken, "PATCH", "/api/v1/repos/"+owner.Name+"/"+repo.Name, http.StatusOK,
			&api.EditRepoOption{Archived: &archived})
		assertWritesRefused(t, token, endpoint, column, issue, http.StatusLocked)
		assert.Equal(t, []int64{issue}, listProjectColumnIssueIDs(t, token, endpoint, column.ID))
	})

	// a user project can hold issues of repositories that a reader of the project cannot see
	for _, ownerType := range []project_module.APIOwnerType{project_module.APIOwnerTypeIndividual, project_module.APIOwnerTypeOrganization} {
		t.Run("hidden issues of "+ownerType.String(), func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()
			projectOwner := owner
			if ownerType == project_module.APIOwnerTypeOrganization {
				projectOwner = forgery.CreateOrganisation(t, owner, nil).AsUser()
			}
			public := forgery.CreateRepository(t, projectOwner, nil)
			private := forgery.CreateRepository(t, projectOwner, &forgery.CreateRepositoryOptions{IsPrivate: true})
			public.Owner, private.Owner = projectOwner, projectOwner
			opts := &runOpts{ownerType: ownerType, owner: projectOwner, token: token}
			project := createProject(t, opts, "queue")
			endpoint := fmt.Sprintf("%s/projects/%d", getProjectAPIBaseString(opts), project.ID)
			column := createProjectColumn(t, token, endpoint, "a")
			secret := addIssueToProject(t, token, endpoint, private, "secret")
			visible := addIssueToProject(t, token, endpoint, public, "visible")

			assert.Equal(t, []int64{secret, visible}, listProjectColumnIssueIDs(t, token, endpoint, column.ID))
			assert.Equal(t, []int64{visible}, listProjectColumnIssueIDs(t, publicOnlyToken, endpoint, column.ID))
			moveProjectColumnIssues(t, publicOnlyToken, endpoint, column.ID, http.StatusUnprocessableEntity, visible, secret)
			assert.Equal(t, []int64{secret, visible}, listProjectColumnIssueIDs(t, token, endpoint, column.ID))
			// a hidden issue that is not named keeps its place after the named ones
			moveProjectColumnIssues(t, publicOnlyToken, endpoint, column.ID, http.StatusNoContent, visible)
			assert.Equal(t, []int64{visible, secret}, listProjectColumnIssueIDs(t, token, endpoint, column.ID))

			if ownerType == project_module.APIOwnerTypeIndividual {
				// another user does not reach a user's board, although the user is public
				requestWithAuth(t, readerToken, "GET", endpoint+"/columns", http.StatusNotFound)
				requestWithAuth(t, readerToken, "GET", fmt.Sprintf("%s/columns/%d/issues", endpoint, column.ID), http.StatusNotFound)
			}
			assertWritesRefused(t, readerToken, endpoint, column, visible, http.StatusForbidden)
		})
	}
}

func TestProjectAPIAnonymousUserProjects(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	// A request without a token for a public user's project used to panic.
	token := getUserToken(t, "user2", auth_model.AccessTokenScopeWriteProject)
	var project api.Project
	DecodeJSON(t, MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/users/user2/projects",
		&api.CreateOrUpdateProjectOptions{
			Title:        "of user2",
			TemplateType: project_module.APITemplateTypeNone.String(),
			CardType:     project_module.APICardTypeTextOnly.String(),
		}).AddTokenAuth(token), http.StatusCreated), &project)
	endpoint := fmt.Sprintf("/api/v1/users/user2/projects/%d", project.ID)
	MakeRequest(t, NewRequest(t, "GET", endpoint).AddTokenAuth(token), http.StatusOK)

	for _, path := range []string{"/api/v1/users/user2/projects", endpoint, endpoint + "/issues", endpoint + "/columns"} {
		MakeRequest(t, NewRequest(t, "GET", path), http.StatusForbidden)
	}
}

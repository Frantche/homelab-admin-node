package ci

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type robotTokenMock struct {
	mu          sync.Mutex
	robots      map[int]map[string]any
	vault       map[string]map[string]any
	nextID      int
	creates     int
	updates     int
	refreshes   int
	repairs     int
	vaultWrites int
	secrets     map[string]string
}

func newRobotTokenMock() *robotTokenMock {
	return &robotTokenMock{
		robots: make(map[int]map[string]any),
		vault:  make(map[string]map[string]any),
		secrets: make(map[string]string),
		nextID: 42,
	}
}

func (m *robotTokenMock) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()

	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/v1/secret/data/"):
		m.readVault(w, strings.TrimPrefix(path, "/v1/secret/data/"))
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/v1/secret/data/"):
		m.writeVault(w, r, strings.TrimPrefix(path, "/v1/secret/data/"))
	case r.Method == http.MethodGet && path == "/api/v2.0/robots":
		m.listRobots(w)
	case r.Method == http.MethodGet && path == "/service/token":
		m.validateRobot(w, r)
	case r.Method == http.MethodPost && path == "/test/corrupt-cluster-pull-in-harbor":
		m.corruptClusterPullInHarbor(w, r)
	case r.Method == http.MethodPost && path == "/api/v2.0/robots":
		m.createRobot(w, r)
	case strings.HasPrefix(path, "/api/v2.0/robots/"):
		m.updateRobot(w, r, path)
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": path})
	}
}

func (m *robotTokenMock) readVault(w http.ResponseWriter, path string) {
	data, ok := m.vault[path]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"errors": []any{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"data": data}})
}

func (m *robotTokenMock) writeVault(w http.ResponseWriter, r *http.Request, path string) {
	var body struct {
		Data map[string]any `json:"data"`
	}
	decodeJSON(r, &body)
	m.vault[path] = body.Data
	m.vaultWrites++
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"version": m.vaultWrites}})
}

func (m *robotTokenMock) listRobots(w http.ResponseWriter) {
	ids := make([]int, 0, len(m.robots))
	for id := range m.robots {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	robots := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		robots = append(robots, m.robots[id])
	}
	writeJSON(w, http.StatusOK, robots)
}

func (m *robotTokenMock) createRobot(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	decodeJSON(r, &body)
	id := m.nextID
	m.nextID++
	m.creates++
	robot := map[string]any{
		"id":          id,
		"name":        "robot$" + body["name"].(string),
		"description": body["description"],
		"level":       "system",
		"disable":     false,
		"expires_at":  -1,
		"permissions": body["permissions"],
	}
	m.robots[id] = robot
	response := cloneMap(robot)
	secret := fmt.Sprintf("CreatedSecret%d", id)
	m.secrets[robot["name"].(string)] = secret
	response["secret"] = secret
	writeJSON(w, http.StatusCreated, response)
}

func (m *robotTokenMock) updateRobot(w http.ResponseWriter, r *http.Request, path string) {
	id, err := strconv.Atoi(strings.TrimPrefix(path, "/api/v2.0/robots/"))
	if err != nil || m.robots[id] == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": path})
		return
	}
	var body map[string]any
	decodeJSON(r, &body)
	switch r.Method {
	case http.MethodPut:
		m.updates++
		for key, value := range body {
			m.robots[id][key] = value
		}
		writeJSON(w, http.StatusOK, map[string]any{})
	case http.MethodPatch:
		if secret, ok := body["secret"].(string); ok && secret != "" {
			m.repairs++
			m.secrets[m.robots[id]["name"].(string)] = secret
			writeJSON(w, http.StatusOK, map[string]any{"secret": ""})
		} else {
			m.refreshes++
			secret := fmt.Sprintf("RefreshedSecret%d", id)
			m.secrets[m.robots[id]["name"].(string)] = secret
			writeJSON(w, http.StatusOK, map[string]any{"secret": secret})
		}
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{})
	}
}

func (m *robotTokenMock) validateRobot(w http.ResponseWriter, r *http.Request) {
	username, password, ok := r.BasicAuth()
	if !ok || m.secrets[username] != password || r.URL.Query().Get("account") != username || r.URL.Query().Get("service") != "harbor-registry" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"errors": []any{map[string]any{"code": "UNAUTHORIZED"}}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": "mock-registry-token"})
}

func (m *robotTokenMock) corruptClusterPullInHarbor(w http.ResponseWriter, _ *http.Request) {
	m.secrets["robot$ci-cluster-pull"] = "out-of-band-secret"
	writeJSON(w, http.StatusOK, map[string]any{"status": "corrupted"})
}

func TestHarborRobotTokens(t *testing.T) {
	mock := newRobotTokenMock()
	server := httptest.NewServer(mock)
	defer server.Close()

	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve test source path")
	}
	repoRoot := filepath.Dir(filepath.Dir(source))
	playbook := filepath.Join(repoRoot, "ci", "playbooks", "harbor-robot-tokens-contracts.yml")
	cmd := exec.Command("ansible-playbook", playbook, "-e", "mock_base_url="+server.URL)
	cmd.Dir = repoRoot
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ansible robot-token contract failed: %v\n%s", err, output)
	}

	mock.mu.Lock()
	assertRobotPermissions(t, mock.robots[42], []string{"*"}, []string{"pull"})
	assertRobotPermissions(t, mock.robots[43], []string{"dockerhub", "quay"}, []string{"pull", "push"})
	assertVaultToken(t, mock.vault["shared/harbor/cluster-pull"], "robot$ci-cluster-pull", "ci-initial", "pull", []string{"*"})
	assertVaultToken(t, mock.vault["shared/harbor/builder"], "robot$ci-builder", "ci-second", "pull_push", []string{"dockerhub", "quay"})
	if got := mock.vault["shared/harbor/builder"]["password"]; got != "RefreshedSecret43" {
		t.Fatalf("rotated builder password = %v, want RefreshedSecret43", got)
	}
	mock.mu.Unlock()

	// An out-of-band Harbor rotation leaves Vault holding the intended secret.
	// Convergence must restore that exact value without writing Vault or rotating.
	corrupt, err := http.Post(server.URL+"/test/corrupt-cluster-pull-in-harbor", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("corrupt mock credential: %v", err)
	}
	corrupt.Body.Close()
	repairStale := exec.Command("ansible-playbook", playbook, "-e", "mock_base_url="+server.URL, "-e", "repair_cluster_pull=true")
	repairStale.Dir = repoRoot
	if output, err := repairStale.CombinedOutput(); err != nil {
		t.Fatalf("out-of-sync Harbor credential was not repaired from OpenBao:\n%s", output)
	} else if !strings.Contains(string(output), "Restore the Harbor robot secret from OpenBao when authentication fails") {
		t.Fatalf("contract did not exercise Harbor credential restoration:\n%s", output)
	}

	mock.mu.Lock()
	defer mock.mu.Unlock()
	if mock.creates != 2 || mock.updates != 0 || mock.refreshes != 1 || mock.repairs != 1 || mock.vaultWrites != 3 {
		t.Fatalf("unexpected reconciliation counts: creates=%d updates=%d refreshes=%d repairs=%d vault_writes=%d",
			mock.creates, mock.updates, mock.refreshes, mock.repairs, mock.vaultWrites)
	}
	if got := mock.secrets["robot$ci-cluster-pull"]; got != "CreatedSecret42" {
		t.Fatalf("Harbor robot password after repair = %v, want the unchanged OpenBao credential", got)
	}
	if got := mock.vault["shared/harbor/cluster-pull"]["password"]; got != "CreatedSecret42" {
		t.Fatalf("OpenBao robot password changed during repair: %v", got)
	}
}

func assertRobotPermissions(t *testing.T, robot map[string]any, projects, actions []string) {
	t.Helper()
	permissions, ok := robot["permissions"].([]any)
	if !ok || len(permissions) != len(projects) {
		t.Fatalf("permissions = %#v, want %d entries", robot["permissions"], len(projects))
	}
	for index, project := range projects {
		permission := permissions[index].(map[string]any)
		if permission["kind"] != "project" || permission["namespace"] != project {
			t.Fatalf("permission %d = %#v, want project %q", index, permission, project)
		}
		access := permission["access"].([]any)
		gotActions := make([]string, 0, len(access))
		for _, entry := range access {
			gotActions = append(gotActions, entry.(map[string]any)["action"].(string))
		}
		if !reflect.DeepEqual(gotActions, actions) {
			t.Fatalf("actions for %q = %v, want %v", project, gotActions, actions)
		}
	}
}

func assertVaultToken(t *testing.T, token map[string]any, username, rotationID, mode string, projects []string) {
	t.Helper()
	if token == nil {
		t.Fatalf("OpenBao token for %q was not written", username)
	}
	if token["username"] != username || token["rotation_id"] != rotationID || token["mode"] != mode {
		t.Fatalf("OpenBao token metadata = %#v", token)
	}
	gotProjects := anyStrings(token["projects"])
	if !reflect.DeepEqual(gotProjects, projects) {
		t.Fatalf("OpenBao projects = %v, want %v", gotProjects, projects)
	}
	var dockerConfig struct {
		Auths map[string]struct {
			Username string `json:"username"`
		} `json:"auths"`
	}
	if err := json.Unmarshal([]byte(token[".dockerconfigjson"].(string)), &dockerConfig); err != nil {
		t.Fatalf("decode .dockerconfigjson: %v", err)
	}
	if got := dockerConfig.Auths["harbor.example.com"].Username; got != username {
		t.Fatalf("docker config username = %q, want %q", got, username)
	}
}

func anyStrings(value any) []string {
	items := value.([]any)
	result := make([]string, 0, len(items))
	for _, item := range items {
		result = append(result, item.(string))
	}
	return result
}

func cloneMap(source map[string]any) map[string]any {
	clone := make(map[string]any, len(source))
	for key, value := range source {
		clone[key] = value
	}
	return clone
}

func decodeJSON(r *http.Request, target any) {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		panic(err)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		panic(err)
	}
}

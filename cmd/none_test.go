package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eznix86/ekconf/internal/config"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

const (
	oneRealContext  = "keychain: false\ncurrent: \"\"\ncontexts:\n  staging: {}\n"
	realIsActive    = "keychain: false\ncurrent: staging\ncontexts:\n  staging: {}\n"
	legacyNoneInUse = "keychain: false\ncurrent: none\ncontexts:\n  none: {}\n"
)

func runForOutput(t *testing.T, args ...string) (string, error) {
	t.Helper()
	output := captureOutput(t)
	err := executeCommand(args...)
	return output(), err
}

func writeLegacyNoneStore(t *testing.T) {
	t.Helper()
	writeTestConfigYAML(t, legacyNoneInUse)
	kc := clientcmdapi.NewConfig()
	kc.Contexts["none"] = &clientcmdapi.Context{Cluster: "none/cluster", AuthInfo: "none/user"}
	kc.Clusters["none/cluster"] = &clientcmdapi.Cluster{Server: "https://legacy.example.com"}
	kc.AuthInfos["none/user"] = &clientcmdapi.AuthInfo{Token: "legacy-token"}
	writeRenameFixture(t, kc)
}

func loadCurrent(t *testing.T) string {
	t.Helper()
	cfg, err := config.Load()
	require.NoError(t, err)
	return cfg.Current
}

func TestUse_NoneWorksWithoutAnyConfigFile(t *testing.T) {
	setupTestHome(t)

	got, err := runForOutput(t, "use", "none")

	require.NoError(t, err)
	assert.Equal(t, "Switched to context 'none'\n", got)
	assert.Empty(t, loadCurrent(t))
}

func TestUse_NoneLeavesTheActiveContextWithoutStoringAName(t *testing.T) {
	setupTestHome(t)
	writeTestConfigYAML(t, "keychain: false\ncurrent: prod\ncontexts:\n  prod:\n    expires: \"2001-01-01T00:00:00Z\"\n")
	var stderr strings.Builder
	rootCmd.SetErr(&stderr)

	_, err := runForOutput(t, "use", "none")

	require.NoError(t, err)
	assert.Empty(t, stderr.String())
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Empty(t, cfg.Current)
	assert.NotContains(t, cfg.Contexts, "none")
}

func TestLS_ShowsOnlyActiveNoneOnAFreshInstall(t *testing.T) {
	setupTestHome(t)

	got, err := runForOutput(t, "ls")

	require.NoError(t, err)
	assert.Equal(t, "  NAME\n* none\n", got)
}

func TestLS_ListsNoneBeforeEarlierNames(t *testing.T) {
	setupTestHome(t)
	writeTestConfigYAML(t, "keychain: false\ncurrent: alpha\ncontexts:\n  alpha: {}\n")

	got, err := runForOutput(t, "ls")

	require.NoError(t, err)
	assert.Equal(t, "  NAME\n  none\n* alpha\n", got)
}

func TestLS_NeverMarksALegacyStoredNone(t *testing.T) {
	setupTestHome(t)
	writeTestConfigYAML(t, legacyNoneInUse)

	got, err := runForOutput(t, "ls")

	require.NoError(t, err)
	assert.Equal(t, "  NAME\n* none\n  none\n", got)
}

func TestExec_NoneNeverStartsTheCommandOrAsksForAPassword(t *testing.T) {
	tests := []struct {
		name   string
		config string
		prefix []string
	}{
		{"none active, no name", oneRealContext, []string{"--"}},
		{"none active, no dash", oneRealContext, nil},
		{"none named before the dash", realIsActive, []string{"none", "--"}},
		{"none named without a dash", realIsActive, []string{"none"}},
		{"legacy stored none is active", legacyNoneInUse, []string{"--"}},
		{"legacy stored none is named", legacyNoneInUse, []string{"none", "--"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupTestHome(t)
			writeTestConfigYAML(t, tt.config)
			marker := filepath.Join(t.TempDir(), "started")
			args := append([]string{"exec", "--no-shell"}, tt.prefix...)

			err := executeCommand(append(args, "touch", marker)...)

			require.EqualError(t, err, "context 'none' points to no cluster, run 'ekconf use <name>' or 'ekconf exec <name> -- <cmd>'")
			assert.NoFileExists(t, marker)
		})
	}
}

func TestExec_NoneWithoutACommandReportsNone(t *testing.T) {
	for _, args := range [][]string{{"exec", "none"}, {"exec", "none", "--"}} {
		setupTestHome(t)

		err := executeCommand(args...)

		require.ErrorIs(t, err, errNoneExec, args)
	}
}

func TestExec_UnknownNameIsReportedWhileNoneIsActive(t *testing.T) {
	for _, yaml := range []string{oneRealContext, "keychain: false\n"} {
		setupTestHome(t)
		writeTestConfigYAML(t, yaml)

		err := executeCommand("exec", "missing", "--", "echo", "hi")

		require.EqualError(t, err, "unknown context: missing")
	}
}

func TestExec_ExplicitContextRunsWhileNoneIsActive(t *testing.T) {
	setupTestHome(t)
	writeTestConfigYAML(t, oneRealContext)
	writeTestConfigEnc(t)
	passwordFlag = "test-password"
	marker := filepath.Join(t.TempDir(), "started")

	err := executeCommand("exec", "--no-shell", "staging", "--", "touch", marker)

	require.NoError(t, err)
	assert.FileExists(t, marker)
}

func TestExec_NoneAfterTheDashIsACommand(t *testing.T) {
	setupTestHome(t)
	writeTestConfigYAML(t, "keychain: false\ncurrent: staging\ncontexts:\n  staging: {}\n  none: {}\n")
	writeTestConfigEnc(t)
	passwordFlag = "test-password"
	bin := t.TempDir()
	marker := filepath.Join(bin, "started")
	require.NoError(t, os.WriteFile(filepath.Join(bin, "none"), []byte("#!/bin/sh\n: > \""+marker+"\"\n"), 0o700))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	err := executeCommand("exec", "--no-shell", "--", "none")

	require.NoError(t, err)
	assert.FileExists(t, marker)
}

func writeCommandOnPath(t *testing.T, name, script string) {
	t.Helper()
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestExec_LeadingDashNeverPicksAContextWhileNoneIsActive(t *testing.T) {
	setupTestHome(t)
	writeTestConfigYAML(t, oneRealContext)
	writeTestConfigEnc(t)
	passwordFlag = "test-password"
	marker := filepath.Join(t.TempDir(), "started")
	writeCommandOnPath(t, "staging", ": > \""+marker+"\"")

	for _, args := range [][]string{{"staging"}, {"staging", "touch", marker}} {
		err := executeCommand(append([]string{"exec", "--no-shell", "--"}, args...)...)

		require.ErrorIs(t, err, errNoneExec, args)
		assert.NoFileExists(t, marker)
	}
}

func TestExec_LeadingDashRunsACommandNamedLikeAContextOnTheActiveOne(t *testing.T) {
	setupTestHome(t)
	writeTestConfigYAML(t, "keychain: false\ncurrent: test-cluster\ncontexts:\n  test-cluster: {}\n  staging: {}\n")
	writeTestConfigEnc(t)
	passwordFlag = "test-password"
	seen := filepath.Join(t.TempDir(), "kubeconfig")
	writeCommandOnPath(t, "staging", "cat \"$KUBECONFIG\" > \""+seen+"\"")

	err := executeCommand("exec", "--no-shell", "--", "staging")

	require.NoError(t, err)
	written, err := os.ReadFile(seen)
	require.NoError(t, err)
	assert.Contains(t, string(written), "current-context: test-cluster")
}

func writeExistingKubeconfig(t *testing.T, currentContext string) {
	t.Helper()
	existing := clientcmdapi.NewConfig()
	existing.CurrentContext = currentContext
	existing.Contexts["mine"] = &clientcmdapi.Context{Cluster: "mine"}
	existing.Clusters["mine"] = &clientcmdapi.Cluster{Server: "https://mine.example.com"}
	path, err := kubeconfigPath()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, clientcmd.WriteToFile(*existing, path))
}

func TestEject_NoneWritesNoCurrentContextFromTheStore(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		setup func(t *testing.T)
		want  string
	}{
		{"overwrite", []string{"eject", "--force"}, func(*testing.T) {}, ""},
		{"merge into a file without one", []string{"eject", "--merge", "--force"}, func(t *testing.T) { writeExistingKubeconfig(t, "") }, ""},
		{"merge keeps the one in the file", []string{"eject", "--merge", "--force"}, func(t *testing.T) { writeExistingKubeconfig(t, "mine") }, "mine"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupTestHome(t)
			writeTestConfigYAML(t, oneRealContext)
			writeTestConfigEnc(t)
			passwordFlag = "test-password"
			tt.setup(t)

			_, err := runForOutput(t, tt.args...)

			require.NoError(t, err)
			path, err := kubeconfigPath()
			require.NoError(t, err)
			written, err := clientcmd.LoadFromFile(path)
			require.NoError(t, err)
			assert.Equal(t, tt.want, written.CurrentContext)
		})
	}
}

func TestNS_RefusesNone(t *testing.T) {
	for _, yaml := range []string{oneRealContext, legacyNoneInUse} {
		setupTestHome(t)
		writeTestConfigYAML(t, yaml)

		err := executeCommand("ns", "kube-system")

		require.EqualError(t, err, "context 'none' has no namespace, run 'ekconf use <name>' first")
		cfg, err := config.Load()
		require.NoError(t, err)
		for name, entry := range cfg.Contexts {
			assert.Empty(t, entry.Namespace, name)
		}
	}
}

func TestAddAndImport_RejectTheReservedName(t *testing.T) {
	kubeconfig := "apiVersion: v1\nkind: Config\nclusters:\n- name: c\n  cluster:\n    server: https://example.com\ncontexts:\n- name: %s\n  context:\n    cluster: c\n"
	tests := []struct {
		name    string
		context string
		args    func(path string) []string
		wantErr string
	}{
		{
			"add a none context", "none",
			func(path string) []string { return []string{"add", path} },
			"context name 'none' is reserved, use -n to choose a different name",
		},
		{
			"add renamed to none", "other",
			func(path string) []string { return []string{"add", path, "-n", "none"} },
			"context name 'none' is reserved, use -n to choose a different name",
		},
		{
			"import a none context", "none",
			func(string) []string { return []string{"import"} },
			"context name 'none' is reserved, rename the context in the source file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupTestHome(t)
			passwordFlag = "test-password"
			path := filepath.Join(os.Getenv("HOME"), ".kube", "config")
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.WriteFile(path, []byte(strings.Replace(kubeconfig, "%s", tt.context, 1)), 0o600))

			err := executeCommand(tt.args(path)...)

			require.EqualError(t, err, tt.wantErr)
			encPath, err := config.EncPath()
			require.NoError(t, err)
			assert.NoFileExists(t, encPath)
		})
	}
}

func TestAdd_ReservedNameAmongSeveralPointsAtTheSourceFile(t *testing.T) {
	setupTestHome(t)
	passwordFlag = "test-password"
	source := clientcmdapi.NewConfig()
	source.Contexts["none"] = &clientcmdapi.Context{Cluster: "c"}
	source.Contexts["other"] = &clientcmdapi.Context{Cluster: "c"}
	source.Clusters["c"] = &clientcmdapi.Cluster{Server: "https://example.com"}
	path := filepath.Join(t.TempDir(), "several.yaml")
	require.NoError(t, clientcmd.WriteToFile(*source, path))

	err := executeCommand("add", path)

	require.EqualError(t, err, "context name 'none' is reserved, rename the context in the source file")
}

func TestRename_RejectsNoneAsTheNewName(t *testing.T) {
	setupTestHome(t)
	writeTestConfigYAML(t, oneRealContext)
	writeTestConfigEnc(t)
	passwordFlag = "test-password"

	err := executeCommand("rename", "staging", "none")

	require.EqualError(t, err, "context name 'none' is reserved")
}

func TestRename_LegacyNoneCanBeRenamedAway(t *testing.T) {
	setupTestHome(t)
	writeLegacyNoneStore(t)
	passwordFlag = "test-password"

	_, err := runForOutput(t, "rename", "none", "legacy")

	require.NoError(t, err)
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Empty(t, cfg.Current)
	assert.Contains(t, cfg.Contexts, "legacy")
	assert.NotContains(t, cfg.Contexts, "none")
	kubeconfig, err := loadDecryptedKubeconfig([]byte("test-password"))
	require.NoError(t, err)
	assert.Contains(t, kubeconfig.Contexts, "legacy")
}

func TestView_LegacyNoneStillReadable(t *testing.T) {
	setupTestHome(t)
	writeLegacyNoneStore(t)
	passwordFlag = "test-password"

	got, err := runForOutput(t, "view", "none")

	require.NoError(t, err)
	assert.Contains(t, got, "https://legacy.example.com")
}

func TestRM_LegacyNoneLandsOnTheBuiltIn(t *testing.T) {
	setupTestHome(t)
	writeLegacyNoneStore(t)
	passwordFlag = "test-password"

	_, err := runForOutput(t, "rm", "none")

	require.NoError(t, err)
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Empty(t, cfg.Current)
	assert.NotContains(t, cfg.Contexts, "none")
}

func TestCompletion_NoneIsOfferedForUseOnly(t *testing.T) {
	setupTestHome(t)
	writeTestConfigYAML(t, oneRealContext)
	completions := func(cmd *cobra.Command) []string {
		names, _ := cmd.ValidArgsFunction(cmd, nil, "")
		return names
	}

	assert.Equal(t, []string{"none", "staging"}, completions(useCmd))
	for _, cmd := range []*cobra.Command{execCmd, rmCmd, viewCmd, renameCmd, ejectCmd} {
		assert.Equal(t, []string{"staging"}, completions(cmd), cmd.Name())
	}
}

func TestCompletion_LegacyNoneIsNotRepeatedNorOfferedForExec(t *testing.T) {
	setupTestHome(t)
	writeTestConfigYAML(t, legacyNoneInUse)

	forUse, _ := useCmd.ValidArgsFunction(useCmd, nil, "")
	forExec, _ := execCmd.ValidArgsFunction(execCmd, nil, "")

	assert.Equal(t, []string{"none"}, forUse)
	assert.Empty(t, forExec)
}

func TestConfigList_NamesNoneWhenNothingIsActive(t *testing.T) {
	setupTestHome(t)

	got, err := runForOutput(t, "config", "list")

	require.NoError(t, err)
	assert.Contains(t, got, "current: none\n")
}

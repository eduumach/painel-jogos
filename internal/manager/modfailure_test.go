package manager

import (
	"strings"
	"testing"
)

// realNeoForgeLog is the tail of a container that really died this way: JEI
// pulled MezzConfig, which only ships beta builds for NeoForge 1.21.1, and
// itzg refused the lot. The panel used to show nothing at all.
const realNeoForgeLog = `
[0;39m[1;31m[mc-image-helper] 01:23:47.098 ERROR : 'modrinth' command failed. Version is 1.78.3
[0;39mNoApplicableVersionsException(project=Project(slug=null, id=7tEfOcA7, title=7tEfOcA7, projectType=null, serverSide=null), versions=[Version(id=V6oWFnxW, projectId=7tEfOcA7, name=MezzConfig 0.7.1 for NeoForge 1.21.1, versionType=beta), Version(id=sPQlt1iR, projectId=7tEfOcA7, name=MezzConfig 0.6.11 for NeoForge 1.21.1, versionType=beta)], versionType=VersionTypePref(versionType=release, prefersBest=false))
	at me.itzg.helpers.modrinth.ModrinthCommand.processProjects(ModrinthCommand.java:201)
	at me.itzg.helpers.McImageHelper.main(McImageHelper.java:193)
`

func TestExplainBetaOnlyDependency(t *testing.T) {
	f, ok := ExplainFailure(strings.Split(realNeoForgeLog, "\n"))
	if !ok {
		t.Fatal("não reconheceu a falha de versão")
	}
	for _, want := range []string{"MezzConfig", "beta", "NeoForge 1.21.1", "release"} {
		if !strings.Contains(f.Summary, want) {
			t.Errorf("a explicação não cita %q: %s", want, f.Summary)
		}
	}
	if !strings.Contains(f.Hint, "beta") {
		t.Errorf("a dica devia oferecer aceitar beta: %q", f.Hint)
	}
	if strings.Contains(f.Summary, "at me.itzg") {
		t.Error("a explicação não pode ser o stack trace")
	}
}

func TestExplainFallsBackToTheErrorLine(t *testing.T) {
	log := []string{
		"[mc-image-helper] 10:00:00 INFO  : baixando",
		"[0;39m[1;31m[mc-image-helper] 10:00:01 ERROR : failed to download file",
		"\tat java.base/java.lang.Thread.run(Unknown Source)",
	}
	f, ok := ExplainFailure(log)
	if !ok {
		t.Fatal("devia reconhecer pela linha de ERROR")
	}
	if len(f.Lines) == 0 || !strings.Contains(strings.Join(f.Lines, " "), "failed to download") {
		t.Errorf("devia carregar a linha do log: %+v", f)
	}
	for _, l := range f.Lines {
		if strings.HasPrefix(strings.TrimSpace(l), "at ") {
			t.Errorf("stack trace vazou para a tela: %q", l)
		}
	}
}

func TestExplainSaysNothingOnACleanLog(t *testing.T) {
	log := []string{
		"[12:00:00] [Server thread/INFO]: Done (14.3s)! For help, type \"help\"",
		"[12:00:00] [Server thread/INFO]: RCON running on 0.0.0.0:25575",
	}
	if f, ok := ExplainFailure(log); ok {
		t.Errorf("log limpo não é falha: %+v", f)
	}
}

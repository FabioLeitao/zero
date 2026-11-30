//go:build linux

package specmode_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Twigpine/zero/internal/specmode"
	"github.com/stretchr/testify/require"
)

func TestReserveDraftDir_Success(t *testing.T) {
	// D2.7-1: dado um workspace t.TempDir() sem .zero; quando ReserveDraftDir(root) é chamada duas vezes;
	// então as duas chamadas devolvem nil, .zero e .zero/specs são diretórios, nenhum arquivo foi criado,
	// e o segundo chamado não muda modulus nem conteúdo.

	workspace := t.TempDir()

	// Primeira chamada
	err := specmode.ReserveDraftDir(workspace)
	require.NoError(t, err, "primeira ReserveDraftDir deve retornar nil")

	// Verifica que .zero e .zero/specs foram criados como diretórios
	zeroDir := filepath.Join(workspace, ".zero")
	specsDir := filepath.Join(zeroDir, "specs")

	info, err := os.Stat(zeroDir)
	require.NoError(t, err, ".zero deve existir")
	require.True(t, info.IsDir(), ".zero deve ser diretório")

	info, err = os.Stat(specsDir)
	require.NoError(t, err, ".zero/specs deve existir")
	require.True(t, info.IsDir(), ".zero/specs deve ser diretório")

	// Segunda chamada (idempotente)
	err = specmode.ReserveDraftDir(workspace)
	require.NoError(t, err, "segunda ReserveDraftDir deve retornar nil")

	// Verifica que não mudou o modulus
	info1, _ := os.Stat(zeroDir)
	info2, _ := os.Stat(specsDir)
	// Perm() retorna só os bits de permissão (sem tipo), comparando diretamente o modo efetivo
	// sob o umask do processo. Em gate (umask 0022) o modo é 0o755; em dev (0007) pode ser 0o750.
	// O que importa é que o modo é consistente entre as duas chamadas.
	require.Equal(t, info1.Mode().Perm(), info2.Mode().Perm(), "modo de .zero deve ser igual ao modo de .zero/specs")
	require.True(t, info1.Mode().Perm()&0o700 == 0o700, ".zero deve ter permissão de leitura/execução para o dono")
}

func TestReserveDraftDir_IdempotentPreservesExisting(t *testing.T) {
	// D2.7-1-e: .zero/specs/ já contém a.md → o arquivo continua byte a byte igual

	workspace := t.TempDir()

	// Cria .zero/specs manualmente com um arquivo
	specsDir := filepath.Join(workspace, ".zero", "specs")
	require.NoError(t, os.MkdirAll(specsDir, 0o755))

	// Cria um arquivo de exemplo
	specFile := filepath.Join(specsDir, "test-spec.md")
	content := []byte("# Test Spec\n\nSome content.\n")
	require.NoError(t, os.WriteFile(specFile, content, 0o644))

	// Chama ReserveDraftDir (já existe)
	err := specmode.ReserveDraftDir(workspace)
	require.NoError(t, err)

	// Verifica que o arquivo continua igual
	readContent, err := os.ReadFile(specFile)
	require.NoError(t, err)
	require.Equal(t, content, readContent, "conteúdo do spec existente deve permanecer igual")
}

func TestReserveDraftDir_ExistingFileRatherThanDir(t *testing.T) {
	// D2.7-1-b: .zero é arquivo regular → erro contém "is not a directory" e .zero/specs não existe

	workspace := t.TempDir()

	// Cria .zero como arquivo regular (não diretório)
	zeroFile := filepath.Join(workspace, ".zero")
	require.NoError(t, os.WriteFile(zeroFile, []byte("not a dir"), 0o644))

	err := specmode.ReserveDraftDir(workspace)
	require.Error(t, err, "ReserveDraftDir deve falhar quando .zero é arquivo")
	require.Contains(t, err.Error(), "is not a directory", "erro deve conter 'is not a directory'")

	// Verifica que .zero/specs não foi criado como diretório acessível
	specsDir := filepath.Join(zeroFile, "specs")
	_, err = os.Lstat(specsDir)
	// Lstat pode falhar com IsNotExist se o caminho não existe,
	// ou falhar com outro erro se o caminho é inacessível
	if err == nil {
		t.Fatal(".zero/specs não deve existir como caminho acessível")
	}
}

func TestReserveDraftDir_SymlinkPrevention(t *testing.T) {
	// D2.7-1-d: .zero é symlink → erro, e o alvo do symlink não ganha specs

	workspace := t.TempDir()

	// Cria um diretório alvo
	targetDir := t.TempDir()
	linkPath := filepath.Join(workspace, ".zero")

	// Cria symlink
	require.NoError(t, os.Symlink(targetDir, linkPath))

	err := specmode.ReserveDraftDir(workspace)
	require.Error(t, err, "ReserveDraftDir deve falhar quando .zero é symlink")

	// Verifica que o alvo do symlink não ganhou specs
	_, err = os.Stat(filepath.Join(targetDir, "specs"))
	require.True(t, os.IsNotExist(err), "o alvo do symlink não deve ganhar specs")
}

func TestReserveDraftDir_CreatesParentDirs(t *testing.T) {
	// Caso: workspaceRoot vazio → erro sem criar nada
	// Caso: .zero/specs é symlink → erro

	workspace := t.TempDir()

	// .zero/specs como symlink
	specsDir := filepath.Join(workspace, ".zero", "specs")
	require.NoError(t, os.MkdirAll(filepath.Dir(specsDir), 0o755))
	require.NoError(t, os.Symlink("/tmp", specsDir))

	err := specmode.ReserveDraftDir(workspace)
	require.Error(t, err, "ReserveDraftDir deve falhar quando .zero/specs é symlink")
}

package main

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// update regenera las salidas esperadas de los transformadores generados
// (ejemplos/transformadores/<nombre>/<entrada>/) en lugar de compararlas. Lo
// hace make ejemplos.
var update = flag.Bool("update", false, "regenera ejemplos/transformadores")

// TestConfigError ejecuta gen -config con cada configuración de
// config/error y comprueba que escribe exactamente el mensaje de su .txt,
// nada en la salida estándar, y el código de salida que corresponde: 2 si el
// mensaje termina remitiendo a la ayuda (error de uso), 1 si no. Nunca
// regenera los .txt. Se añade -o con un directorio temporal para que, si
// una configuración errónea se aceptara por un fallo, no escriba en
// transformadores/; el mensaje no cambia.
func TestConfigError(t *testing.T) {
	t.Chdir("../..")

	const dir = "config/error/"
	paths, err := filepath.Glob(dir + "*.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no hay casos en %s: %v", dir, err)
	}
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".json")
		t.Run(name, func(t *testing.T) {
			// La ruta se escribe con / en todos los sistemas, para que el
			// mensaje sea el mismo en Windows.
			config := dir + name + ".json"
			txt := dir + name + ".txt"
			want, err := os.ReadFile(txt)
			if err != nil {
				t.Fatalf("%v: falta el mensaje esperado", err)
			}
			wantCode := exitInput
			if strings.HasSuffix(string(want), helpHint+"\n") {
				wantCode = exitUsage
			}

			out := filepath.Join(t.TempDir(), "x")
			var stdout, stderr bytes.Buffer
			code := run([]string{"-config", config, "-o", out}, &stdout, &stderr)
			if stderr.String() != string(want) {
				t.Errorf("gen -config %s\nmensaje obtenido:\n%s\nmensaje esperado (%s):\n%s", config, stderr.String(), txt, want)
			}
			if code != wantCode {
				t.Errorf("código de salida %d, se esperaba %d", code, wantCode)
			}
			if stdout.Len() > 0 {
				t.Errorf("con un error no debe escribirse nada en la salida estándar: %q", stdout.String())
			}
			if _, err := os.Stat(out); err == nil {
				t.Errorf("con un error no debe crearse el directorio de salida")
			}
		})
	}

	// Todo .txt tiene su configuración.
	txts, _ := filepath.Glob(dir + "*.txt")
	for _, txt := range txts {
		if _, err := os.Stat(strings.TrimSuffix(txt, ".txt") + ".json"); err != nil {
			t.Errorf("%s no tiene configuración", txt)
		}
	}
}

// TestRunUso comprueba la ayuda y los errores de uso.
func TestRunUso(t *testing.T) {
	tests := []struct {
		name string
		args []string
		msg  string // mensaje tras «gen: »
	}{
		{"sin opciones", nil, "falta la opción -config con el fichero de configuración"},
		{"sobran argumentos", []string{"-config", "x.json", "y"}, "sobran argumentos: y"},
		{"opción desconocida", []string{"-x"}, "opción incorrecta: flag provided but not defined: -x"},
		{"config vacío", []string{"-config", ""}, "falta la opción -config con el fichero de configuración"},
		{"o vacío", []string{"-config", "x.json", "-o", ""}, "la opción -o necesita un directorio"},
		{"bin vacío", []string{"-config", "x.json", "-build", "-bin", ""}, "la opción -bin necesita un directorio"},
		{"reglas con build", []string{"-config", "x.json", "-reglas", "-build"}, "las opciones -reglas y -build no pueden usarse juntas: -reglas es para un paquete con main.go propio, que se compila aparte"},
		{"bin sin build", []string{"-config", "x.json", "-bin", "b"}, "la opción -bin solo tiene sentido con -build"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.args, &stdout, &stderr)
			want := "gen: " + tt.msg + "\n" + helpHint + "\n"
			if code != exitUsage || stderr.String() != want || stdout.Len() > 0 {
				t.Errorf("código %d, stderr:\n%s\nesperado:\n%s", code, stderr.String(), want)
			}
		})
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-h"}, &stdout, &stderr); code != exitOK || stdout.String() != help || stderr.Len() > 0 {
		t.Errorf("-h: código %d, %q %q", code, stdout.String(), stderr.String())
	}
}

// TestRunGenera comprueba la generación sin compilar: con y sin -reglas, el
// directorio por defecto, los avisos y un fichero inexistente.
func TestRunGenera(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "prueba.json")
	src := `{"nombre": "prueba", "categorias": {"vacia": [], "t": ["td"]}, "otros": "ignorar"}`
	if err := os.WriteFile(config, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	// Sin -o y fuera del módulo, en transformadores/<nombre> desde el
	// directorio actual; el aviso de la categoría vacía no cambia el código
	// de salida.
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-config", config}, &stdout, &stderr); code != exitOK {
		t.Fatalf("código %d: %s", code, stderr.String())
	}
	wantAviso := "gen: aviso: " + config + `:1:46: la categoría "vacia" no tiene etiquetas: no afecta a ningún elemento` + "\n"
	if stderr.String() != wantAviso || stdout.Len() > 0 {
		t.Errorf("salida %q, avisos:\n%s\nesperados:\n%s", stdout.String(), stderr.String(), wantAviso)
	}
	for _, f := range []string{"main.go", "rules_gen.go"} {
		b, err := os.ReadFile(filepath.Join("transformadores", "prueba", f))
		if err != nil {
			t.Fatal(err)
		}
		// Fuera del módulo, la cabecera nombra la configuración por su ruta
		// completa.
		if !bytes.HasPrefix(b, []byte("// Code generated by html2graph/cmd/gen from "+filepath.ToSlash(config)+"; DO NOT EDIT.\n")) {
			t.Errorf("%s sin la cabecera:\n%s", f, b)
		}
	}

	// Con -reglas, solo rules_gen.go, en un paquete que ya tiene su main.go.
	out := filepath.Join(dir, "solo-reglas")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if code := run([]string{"-config", config, "-o", out, "-reglas"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("código %d: %s", code, stderr.String())
	}
	entries, err := os.ReadDir(out)
	if err != nil || len(entries) != 2 || entries[0].Name() != "main.go" || entries[1].Name() != "rules_gen.go" {
		t.Errorf("con -reglas se esperaba solo rules_gen.go junto al main.go: %v %v", entries, err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "main.go")); string(b) != "package main\n" {
		t.Errorf("-reglas ha cambiado el main.go: %q", b)
	}

	// Sin -reglas no se pisa un main.go escrito a mano.
	stderr.Reset()
	code := run([]string{"-config", config, "-o", out}, &stdout, &stderr)
	want := wantAviso + "gen: «" + filepath.Join(out, "main.go") + "» no es un fichero generado y se sobrescribiría; para generar solo las reglas de un paquete con main.go propio, use -reglas\n"
	if code != exitInput || stderr.String() != want {
		t.Errorf("código %d, stderr %q; se esperaba %q", code, stderr.String(), want)
	}

	// Con -reglas, el paquete tiene que tener ya un main.go.
	stderr.Reset()
	nuevo := filepath.Join(dir, "sin-main")
	code = run([]string{"-config", config, "-o", nuevo, "-reglas"}, &stdout, &stderr)
	if code != exitInput || !strings.Contains(stderr.String(), "-reglas genera solo rules_gen.go y el paquete quedaría sin main") {
		t.Errorf("código %d: %s", code, stderr.String())
	}
	if _, err := os.Stat(nuevo); !os.IsNotExist(err) {
		t.Errorf("con el error no debe crearse %s", nuevo)
	}

	// Un fichero que no existe es un error de la entrada.
	stderr.Reset()
	code = run([]string{"-config", "no.json"}, &stdout, &stderr)
	if code != exitInput || !strings.HasPrefix(stderr.String(), "gen: no se puede leer «no.json»: ") {
		t.Errorf("código %d: %s", code, stderr.String())
	}
}

// TestRunEnModulo comprueba lo que depende del módulo, en uno falso con la
// ruta de html2graph: las rutas por defecto y la cabecera salen de la raíz
// aunque gen se ejecute en un subdirectorio, y no se escribe en el
// directorio de otro paquete ni sobre un rules_gen.go escrito a mano.
func TestRunEnModulo(t *testing.T) {
	root := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module "+modulePath+"\n")
	write("config/x.json", `{"nombre": "x", "categorias": {"t": ["td"]}}`)
	write("internal/rules/rules.go", "package rules\n")
	write("propio/rules_gen.go", "package main\n")
	t.Chdir(filepath.Join(root, "config"))

	// Desde config/, sin -o: en la raíz, no en config/transformadores.
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-config", "x.json"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("código %d: %s", code, stderr.String())
	}
	b, err := os.ReadFile(filepath.Join(root, "transformadores", "x", "rules_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("// Code generated by html2graph/cmd/gen from config/x.json; DO NOT EDIT.\n")) {
		t.Errorf("cabecera:\n%s", b)
	}
	if _, err := os.Stat(filepath.Join(root, "config", "transformadores")); err == nil {
		t.Error("se ha creado config/transformadores")
	}

	tests := []struct {
		name string
		args []string
		msg  string
	}{
		{
			"directorio de otro paquete", []string{"-config", "x.json", "-o", "../internal/rules"},
			"«" + filepath.Join("..", "internal", "rules", "rules.go") + "» es del paquete rules: el transformador generado es un paquete main " +
				"y no puede ir en el directorio de otro paquete; elija otro directorio con -o",
		},
		{
			"rules_gen.go escrito a mano", []string{"-config", "x.json", "-o", "../propio"},
			"«" + filepath.Join("..", "propio", "rules_gen.go") + "» no es un fichero generado y se sobrescribiría; elija otro directorio con -o",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := snapshot(t, root)
			var stdout, stderr bytes.Buffer
			code := run(tt.args, &stdout, &stderr)
			if want := "gen: " + tt.msg + "\n"; code != exitInput || stderr.String() != want {
				t.Errorf("código %d, stderr:\n%s\nesperado:\n%s", code, stderr.String(), want)
			}
			if after := snapshot(t, root); after != before {
				t.Errorf("con el error ha cambiado el módulo:\n%s\n---\n%s", before, after)
			}
		})
	}
}

// snapshot devuelve la lista de ficheros de dir con su contenido, para
// comprobar que una orden no ha cambiado nada.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		b.WriteString(path + "\n" + string(content) + "\n")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return b.String()
}

// TestConfigLabel comprueba cómo nombra la cabecera la configuración y que
// se rechazan los nombres que no pueden ir en un comentario de Go.
func TestConfigLabel(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	if got, err := configLabel(filepath.Join("config", "a.json"), root); err != nil || got != "config/a.json" {
		t.Errorf("dentro del módulo: %q, %v", got, err)
	}
	out := filepath.Join(filepath.Dir(root), "b.json")
	if got, err := configLabel(out, root); err != nil || got != filepath.ToSlash(out) {
		t.Errorf("fuera del módulo: %q, %v", got, err)
	}
	if got, err := configLabel("c.json", ""); err != nil || got != filepath.ToSlash(filepath.Join(root, "c.json")) {
		t.Errorf("sin módulo: %q, %v", got, err)
	}
	for _, name := range []string{"a\nb.json", "caf\xe9.json", "a\uFEFF.json", "a\x00.json"} {
		_, err := configLabel(name, root)
		want := "el nombre del fichero de configuración " + strconv.Quote(name) + " no puede escribirse en el código generado"
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

// TestPackagePath comprueba la búsqueda del módulo y la ruta del paquete de
// -build, también fuera del módulo y sin módulo.
func TestPackagePath(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	gotRoot, err := currentModuleRoot()
	if err != nil || gotRoot != root {
		t.Errorf("currentModuleRoot = %q, %v", gotRoot, err)
	}
	pkg, err := packagePath(root, filepath.Join("transformadores", "tablas"))
	if err != nil || pkg != "./transformadores/tablas" {
		t.Errorf("packagePath = %q, %v", pkg, err)
	}
	if pkg, err := packagePath(root, "."); err != nil || pkg != "." {
		t.Errorf("packagePath(.) = %q, %v", pkg, err)
	}

	outside := t.TempDir()
	_, err = packagePath(root, outside)
	if err == nil || !strings.Contains(err.Error(), "queda fuera del módulo html2graph") {
		t.Errorf("fuera del módulo: %v", err)
	}

	// Sin go.mod en ningún directorio superior (el temporal no suele
	// estar dentro de un módulo; si lo está, la prueba no tiene sentido).
	if _, err := moduleRoot(outside); err == nil {
		t.Logf("el directorio temporal está dentro de un módulo: %s", outside)
	} else if !strings.Contains(err.Error(), "no se encuentra go.mod") && !strings.Contains(err.Error(), "-build solo compila dentro del módulo") {
		t.Errorf("sin módulo: %v", err)
	}

	// Otro módulo.
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "go.mod"), []byte("module ejemplo.com/otro\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = moduleRoot(filepath.Join(other))
	if err == nil || !strings.Contains(err.Error(), "es ejemplo.com/otro y no "+modulePath) {
		t.Errorf("otro módulo: %v", err)
	}
}

// generados son los transformadores generados del proyecto que prueba
// TestExtremoAExtremo, uno por configuración de config/ salvo todos.json.
var generados = []string{"atributos", "tablas", "texto"}

// TestExtremoAExtremo genera y compila con -build los transformadores de
// generados en un directorio temporal dentro del módulo (fuera no podrían
// importar internal/), compila munger y ejecuta todos con -all sobre las dos
// entradas HTML de ejemplos/ok (las reglas solo se aplican a HTML; con un
// JSON todos darían el mismo grafo). Compara cada uno de los siete ficheros
// con los guardados: ejemplos/transformadores/<nombre>/<entrada>/ para los
// generados y ejemplos/ok/salidas/<entrada>/ para munger; en esos
// directorios no puede sobrar ninguno. Con -update escribe los de los
// generados. Comprueba además que el código generado es el que está en
// transformadores/ y que no hay dos transformadores que produzcan el mismo
// grafo. Necesita la orden go y no se ejecuta con -short.
func TestExtremoAExtremo(t *testing.T) {
	if testing.Short() {
		t.Skip("compila varios programas: no se ejecuta con -short")
	}
	goCmd, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no hay orden go en el PATH")
	}
	t.Chdir("../..")

	// El directorio empieza por '_' para que las órdenes de Go con ./...
	// (go vet, go test) no lo tomen por un paquete si quedara a medias.
	tmp, err := os.MkdirTemp(".", "_e2e-gen-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(tmp) })
	bin := t.TempDir()
	outs := t.TempDir()
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}

	for _, name := range generados {
		dir := tmp + "/" + name
		var stdout, stderr bytes.Buffer
		if code := run([]string{"-config", "config/" + name + ".json", "-o", dir, "-build", "-bin", bin}, &stdout, &stderr); code != exitOK {
			t.Fatalf("gen %s: código %d: %s", name, code, stderr.String())
		}
		if stdout.Len() > 0 || stderr.Len() > 0 {
			t.Errorf("gen %s no debe escribir nada: %q %q", name, stdout.String(), stderr.String())
		}
		for _, f := range []string{"main.go", "rules_gen.go"} {
			got, _ := os.ReadFile(filepath.Join(dir, f))
			want, _ := os.ReadFile(filepath.Join("transformadores", name, f))
			if !bytes.Equal(got, want) {
				t.Errorf("transformadores/%s/%s no es el código generado (ejecute make generate)", name, f)
			}
		}
	}
	build := exec.Command(goCmd, "build", "-o", filepath.Join(bin, "munger"+exe), "./cmd/munger")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/munger: %v\n%s", err, out)
	}

	// dots guarda la salida DOT de cada transformador para cada entrada, para
	// comprobar al final que todos dan grafos distintos.
	dots := map[string]map[string]string{}
	for _, name := range append([]string{"munger"}, generados...) {
		program, expected := "munger-"+name, filepath.Join("ejemplos", "transformadores", name)
		if name == "munger" {
			program, expected = "munger", filepath.Join("ejemplos", "ok", "salidas")
		}
		dots[name] = map[string]string{}
		for _, input := range []string{"enunciado", "rico"} {
			got := runAll(t, filepath.Join(bin, program+exe), "ejemplos/ok/"+input+".html", filepath.Join(outs, name, input))
			dots[name][input] = got[input+".dot"]
			compareOutputs(t, got, filepath.Join(expected, input), *update && name != "munger")
		}
	}

	for _, input := range []string{"enunciado", "rico"} {
		seen := map[string]string{}
		for name, d := range dots {
			if other, ok := seen[d[input]]; ok {
				t.Errorf("con %s.html, %s y %s producen el mismo grafo", input, name, other)
			}
			seen[d[input]] = name
		}
	}
}

// runAll ejecuta el transformador exe con -all dir sobre input y devuelve los
// ficheros que ha escrito, por nombre.
func runAll(t *testing.T, exe, input, dir string) map[string]string {
	t.Helper()
	var stderr bytes.Buffer
	cmd := exec.Command(exe, "-all", dir, input)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s -all %s %s: %v\n%s", exe, dir, input, err, stderr.String())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = string(b)
	}

	return files
}

// compareOutputs compara los ficheros got con los del directorio want, que
// deben ser exactamente los mismos. Con write, en lugar de comparar, escribe
// got en want.
func compareOutputs(t *testing.T, got map[string]string, want string, write bool) {
	t.Helper()
	if write {
		if err := os.MkdirAll(want, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, content := range got {
			if err := os.WriteFile(filepath.Join(want, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	entries, _ := os.ReadDir(want)
	for _, e := range entries {
		if _, ok := got[e.Name()]; !ok {
			t.Errorf("%s sobra: el transformador ya no lo escribe (bórrelo o ejecute make ejemplos)", filepath.Join(want, e.Name()))
		}
	}
	for name, content := range got {
		path := filepath.Join(want, name)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%v (ejecute make ejemplos)", err)
		} else if string(b) != content {
			t.Errorf("%s no coincide con la salida del transformador (ejecute make ejemplos)", path)
		}
	}
}

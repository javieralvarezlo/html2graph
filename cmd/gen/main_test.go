package main

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// update regenera las salidas esperadas de los transformadores generados
// (ejemplos/transformadores/<nombre>/rico.dot) en lugar de compararlas. Lo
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

	// Sin -o, en transformadores/<nombre> desde el directorio actual; el
	// aviso de la categoría vacía no cambia el código de salida.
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
		if !bytes.HasPrefix(b, []byte("// Code generated by html2graph/cmd/gen from config/prueba.json; DO NOT EDIT.\n")) {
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

// TestPackagePath comprueba la búsqueda del módulo y la ruta del paquete de
// -build, también fuera del módulo y sin módulo.
func TestPackagePath(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	gotRoot, pkg, err := packagePath(filepath.Join("transformadores", "tablas"))
	if err != nil || gotRoot != root || pkg != "./transformadores/tablas" {
		t.Errorf("packagePath = %q, %q, %v", gotRoot, pkg, err)
	}
	if _, pkg, err := packagePath("."); err != nil || pkg != "." {
		t.Errorf("packagePath(.) = %q, %v", pkg, err)
	}

	outside := t.TempDir()
	_, _, err = packagePath(outside)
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

// TestExtremoAExtremo genera y compila con -build los transformadores tablas
// y texto en un directorio temporal dentro del módulo (fuera no podrían
// importar internal/), compila munger, ejecuta los tres sobre
// ejemplos/ok/rico.html y compara su salida DOT con la esperada:
// ejemplos/transformadores/<nombre>/rico.dot para los generados y
// ejemplos/ok/salidas/rico/rico.dot para munger. Con -update escribe las de
// los generados. Comprueba además que el código generado es el que está en
// transformadores/ y que las tres salidas son distintas. Necesita la orden
// go y no se ejecuta con -short.
func TestExtremoAExtremo(t *testing.T) {
	if testing.Short() {
		t.Skip("compila tres programas: no se ejecuta con -short")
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
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}

	outputs := map[string]string{}
	for _, name := range []string{"tablas", "texto"} {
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
		outputs[name] = runBinary(t, filepath.Join(bin, "munger-"+name+exe))
	}

	build := exec.Command(goCmd, "build", "-o", filepath.Join(bin, "munger"+exe), "./cmd/munger")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/munger: %v\n%s", err, out)
	}
	outputs["munger"] = runBinary(t, filepath.Join(bin, "munger"+exe))

	expected := map[string]string{
		"munger": "ejemplos/ok/salidas/rico/rico.dot",
		"tablas": "ejemplos/transformadores/tablas/rico.dot",
		"texto":  "ejemplos/transformadores/texto/rico.dot",
	}
	for name, path := range expected {
		if *update && name != "munger" {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(outputs[name]), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%v (ejecute make ejemplos)", err)
		} else if outputs[name] != string(want) {
			t.Errorf("la salida de %s no coincide con %s (ejecute make ejemplos):\n%s", name, path, outputs[name])
		}
	}

	if outputs["munger"] == outputs["tablas"] || outputs["munger"] == outputs["texto"] || outputs["tablas"] == outputs["texto"] {
		t.Error("los tres transformadores deben producir salidas distintas")
	}
}

// runBinary ejecuta el transformador exe sobre ejemplos/ok/rico.html y
// devuelve su salida DOT.
func runBinary(t *testing.T, exe string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(exe, "ejemplos/ok/rico.html")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s: %v\n%s", exe, err, stderr.String())
	}

	return stdout.String()
}

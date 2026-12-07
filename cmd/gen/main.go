// Gen es el generador de transformadores de html2graph: lee una
// configuración JSON que dice qué hacer con cada categoría de elementos HTML
// y escribe el código fuente Go de un transformador que la lleva incrustada.
// Con -build, además, lo compila.
//
// El generador sigue el patrón tier generator de Herrington (definición
// abstracta + plantillas → código completo que no se edita a mano); el
// transformador generado sigue siendo un code munger activo, que no sabe que
// existió una configuración. La comprobación de la configuración está en
// internal/genconfig y la generación en internal/gen; este programa solo lee
// las opciones, escribe los ficheros, llama a go build y comunica los
// errores.
//
// Uso:
//
//	gen -config fichero.json [-o dir] [-reglas] [-build] [-bin dir]
//
// Códigos de salida: 0 correcto, 1 error en la configuración, al escribir o
// al compilar, 2 error de uso.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/javieralvarezlo/html2graph/internal/gen"
	"github.com/javieralvarezlo/html2graph/internal/genconfig"
)

// Códigos de salida, los mismos que los de munger.
const (
	exitOK    = 0
	exitInput = 1 // error en la configuración, al escribir o al compilar
	exitUsage = 2 // error en la línea de órdenes
)

// modulePath es la ruta del módulo de html2graph. El código generado
// importa sus paquetes internal/, así que solo compila dentro de él.
const modulePath = "github.com/javieralvarezlo/html2graph"

// helpHint es la línea que sigue a todo mensaje de error de uso.
const helpHint = "Ejecute «gen -h» para ver la ayuda."

// help es el texto de la ayuda (-h).
const help = `Uso: gen -config fichero.json [-o dir] [-reglas] [-build] [-bin dir]

Genera el código fuente de un transformador de html2graph a partir de una
configuración JSON: main.go y rules_gen.go, un paquete main con las reglas
de la configuración incrustadas.

Opciones:
  -config fichero  configuración del transformador (obligatoria)
  -o dir           directorio del paquete que se genera (por defecto,
                   transformadores/<nombre> en la raíz del módulo, con
                   el nombre de la configuración); se crea si no existe
  -reglas          genera solo rules_gen.go, para un paquete cuyo main.go
                   está escrito a mano (el transformador principal,
                   cmd/munger); no se combina con -build
  -build           compila el transformador después de generarlo, con
                   go build, en <bin>/munger-<nombre> (.exe en Windows);
                   el directorio -o tiene que estar dentro del módulo
  -bin dir         directorio de los binarios de -build (por defecto, bin
                   en la raíz del módulo)
  -h               muestra esta ayuda

Ejemplos:
  gen -config config/tablas.json
  gen -config config/tablas.json -build
  gen -config config/texto.json -o transformadores/texto -build -bin bin
  gen -config config/todos.json -o cmd/munger -reglas

Códigos de salida: 0 correcto, 1 error en la configuración, al escribir o al
compilar, 2 error de uso.
`

// main ejecuta el generador con los argumentos de la orden y termina con su
// código de salida.
func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// options son las opciones de una ejecución, ya comprobadas.
type options struct {
	config   string // fichero de configuración
	dir      string // directorio del paquete; vacío para el de por defecto
	onlyRule bool   // -reglas: solo rules_gen.go
	build    bool   // -build: compilar tras generar
	bin      string // directorio de los binarios; vacío para el de por defecto
}

// run ejecuta el generador con los argumentos args (sin el nombre del
// programa), escribe la ayuda en stdout y los mensajes, precedidos de
// «gen: », en stderr, y devuelve el código de salida. Si todo va bien no
// escribe nada, como munger -all.
func run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, help)
		return exitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "gen: %v\n%s\n", err, helpHint)
		return exitUsage
	}

	if err := generate(opts, stderr); err != nil {
		fmt.Fprintf(stderr, "gen: %v\n", err)
		return exitInput
	}

	return exitOK
}

// parseArgs lee las opciones de args y comprueba que la orden es correcta.
// Devuelve flag.ErrHelp si se ha pedido la ayuda, o un error de uso.
func parseArgs(args []string) (options, error) {
	// Como en munger, el paquete flag no escribe nada: los mensajes los
	// escribe run, en español.
	flags := flag.NewFlagSet("gen", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var opts options
	flags.StringVar(&opts.config, "config", "", "configuración")
	flags.StringVar(&opts.dir, "o", "", "directorio del paquete")
	flags.BoolVar(&opts.onlyRule, "reglas", false, "solo rules_gen.go")
	flags.BoolVar(&opts.build, "build", false, "compilar")
	flags.StringVar(&opts.bin, "bin", "", "directorio de los binarios")

	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return options{}, err
	}
	if err != nil {
		return options{}, fmt.Errorf("opción incorrecta: %v", err)
	}

	set := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { set[f.Name] = true })
	switch {
	case flags.NArg() > 0:
		return options{}, fmt.Errorf("sobran argumentos: %s", strings.Join(flags.Args(), " "))
	case opts.config == "":
		return options{}, errors.New("falta la opción -config con el fichero de configuración")
	case set["o"] && opts.dir == "":
		return options{}, errors.New("la opción -o necesita un directorio")
	case set["bin"] && opts.bin == "":
		return options{}, errors.New("la opción -bin necesita un directorio")
	case opts.onlyRule && opts.build:
		// Con -reglas el main.go del paquete es el escrito a mano del
		// transformador principal, que se compila con make build.
		return options{}, errors.New("las opciones -reglas y -build no pueden usarse juntas: -reglas es para un paquete con main.go propio, que se compila aparte")
	case set["bin"] && !opts.build:
		return options{}, errors.New("la opción -bin solo tiene sentido con -build")
	}

	return opts, nil
}

// generate lee la configuración, genera los ficheros del transformador en
// memoria, los escribe y, con -build, lo compila. Los avisos de la
// configuración se escriben en stderr sin detener la generación.
func generate(opts options, stderr io.Writer) error {
	cfg, avisos, err := genconfig.Load(opts.config)
	if err != nil {
		return err
	}
	for _, a := range avisos {
		fmt.Fprintf(stderr, "gen: aviso: %s:%s\n", opts.config, a)
	}

	// Las rutas por defecto (transformadores/<nombre> y bin) son de la raíz
	// del módulo, desde cualquier directorio dentro de él; fuera, del
	// directorio actual. La cabecera del código generado nombra la
	// configuración también desde la raíz, para que no dependa de dónde se
	// ejecute gen.
	root, rootErr := currentModuleRoot()
	if rootErr != nil {
		root = ""
	}
	label, err := configLabel(opts.config, root)
	if err != nil {
		return err
	}
	cfg.Fichero = label
	dir := opts.dir
	if dir == "" {
		dir = fromRoot(root, "transformadores", cfg.Nombre)
	}
	bin := opts.bin
	if bin == "" {
		bin = fromRoot(root, "bin")
	}

	// Lo que puede fallar antes de escribir se comprueba antes: con
	// -build, que haya módulo y que el paquete quede dentro de él;
	// después, generar los ficheros (uno con -reglas, dos sin ella) y
	// comprobar lo que ya hay en el directorio. Un error no deja nada
	// escrito.
	var pkg string
	if opts.build {
		if rootErr != nil {
			return rootErr
		}
		pkg, err = packagePath(root, dir)
		if err != nil {
			return err
		}
	}
	files, err := render(cfg, opts.onlyRule)
	if err != nil {
		return err
	}
	if err := checkDir(dir, opts.onlyRule); err != nil {
		return err
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("no se puede crear el directorio «%s»: %v", dir, cause(err))
	}
	for _, f := range files {
		path := filepath.Join(dir, f.name)
		if err := os.WriteFile(path, f.content, 0o644); err != nil {
			return fmt.Errorf("no se puede escribir «%s»: %v", path, cause(err))
		}
	}

	if opts.build {
		return build(root, pkg, bin, cfg.Nombre)
	}

	return nil
}

// file es un fichero generado: su nombre dentro del directorio del paquete y
// su contenido.
type file struct {
	name    string
	content []byte
}

// render genera los ficheros del transformador: rules_gen.go y, salvo con
// onlyRules, main.go.
func render(cfg *genconfig.Config, onlyRules bool) ([]file, error) {
	rulesSrc, err := gen.Rules(cfg)
	if err != nil {
		return nil, err
	}
	files := []file{{gen.RulesFile, rulesSrc}}
	if onlyRules {
		return files, nil
	}

	mainSrc, err := gen.Main(cfg)
	if err != nil {
		return nil, err
	}

	return append(files, file{gen.MainFile, mainSrc}), nil
}

// currentModuleRoot devuelve la raíz del módulo de html2graph que contiene
// el directorio actual (véase moduleRoot), o un error si no está dentro de
// él.
func currentModuleRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("no se puede saber el directorio actual: %v", err)
	}

	return moduleRoot(cwd)
}

// fromRoot devuelve la ruta de elem dentro de la raíz del módulo root,
// relativa al directorio actual para que los mensajes sean cortos
// (transformadores/tablas desde la raíz, ../transformadores/tablas desde
// config). Sin raíz (root vacío), elem es relativa al directorio actual.
func fromRoot(root string, elem ...string) string {
	path := filepath.Join(elem...)
	if root == "" {
		return path
	}
	abs := filepath.Join(root, path)
	if cwd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(cwd, abs); err == nil {
			return rel
		}
	}

	return abs
}

// configLabel devuelve cómo nombra el código generado el fichero de
// configuración config: su ruta desde la raíz del módulo root, con '/'
// (config/tablas.json), o, si queda fuera del módulo o no lo hay (root
// vacío), su ruta completa. La ruta va en comentarios de Go, así que tiene
// que ser UTF-8 válido y no tener caracteres de control: un salto de línea
// terminaría el comentario y el resto se leería como código.
func configLabel(config, root string) (string, error) {
	// El nombre se comprueba tal como llega, antes de filepath.Abs: en
	// Windows, Abs rechaza un NUL con un error poco claro y convierte los
	// bytes que no son UTF-8 en U+FFFD, así que el resultado ya no los
	// mostraría.
	if err := checkLabel(config); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(config)
	if err != nil {
		return "", fmt.Errorf("ruta «%s» no válida: %v", config, err)
	}
	label := abs
	if root != "" {
		if rel, err := filepath.Rel(root, abs); err == nil && !outside(rel) {
			label = rel
		}
	}
	label = filepath.ToSlash(label)
	if err := checkLabel(label); err != nil {
		return "", err
	}

	return label, nil
}

// checkLabel comprueba que la ruta path puede escribirse en un comentario
// de Go: que es UTF-8 válido y no tiene caracteres de control ni la marca
// BOM.
func checkLabel(path string) error {
	bad := func(r rune) bool { return unicode.IsControl(r) || r == '\uFEFF' }
	if !utf8.ValidString(path) || strings.ContainsFunc(path, bad) {
		return fmt.Errorf("el nombre del fichero de configuración %s no puede escribirse en el código generado, "+
			"que lo cita en un comentario: tiene caracteres de control o no es UTF-8 válido; cámbielo de nombre", strconv.Quote(path))
	}

	return nil
}

// outside dice si la ruta relativa rel (de filepath.Rel) sale del
// directorio desde el que se calculó.
func outside(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// packagePath devuelve la ruta del paquete dir relativa a la raíz del
// módulo root, en la forma que entiende go build (./transformadores/tablas).
// Es un error que dir quede fuera del módulo: el código generado importa
// paquetes internal/, que fuera del módulo no pueden importarse.
func packagePath(root, dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("ruta «%s» no válida: %v", dir, err)
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || outside(rel) {
		return "", fmt.Errorf("el directorio «%s» queda fuera del módulo html2graph (%s): "+
			"el transformador generado importa sus paquetes internal/ y solo puede compilarse dentro de él", dir, root)
	}

	if rel == "." {
		return ".", nil
	}

	return "./" + filepath.ToSlash(rel), nil
}

// checkDir comprueba que los ficheros generados pueden escribirse en el
// directorio dir sin estropear lo que ya hay en él:
//
//   - rules_gen.go, si existe, tiene que ser un fichero generado;
//   - sin -reglas (onlyRules falso), el main.go que hubiera también; con
//     -reglas tiene que existir ya uno, porque si no el paquete quedaría
//     sin main y no compilaría;
//   - el resto de ficheros .go tienen que ser del paquete main (o de sus
//     pruebas, main_test): el transformador es un paquete main, y en el
//     directorio de otro paquete (-o internal/rules) dejaría el módulo sin
//     compilar.
//
// Un directorio que no existe siempre vale, salvo con -reglas.
func checkDir(dir string, onlyRules bool) error {
	mainPath := filepath.Join(dir, gen.MainFile)
	mainSrc, err := os.ReadFile(mainPath)
	switch {
	case onlyRules && err != nil:
		return fmt.Errorf("«%s» no existe: -reglas genera solo rules_gen.go y el paquete quedaría sin main; genere sin -reglas o escriba antes el main.go", mainPath)
	case !onlyRules && err == nil && !generated(mainSrc):
		return fmt.Errorf("«%s» no es un fichero generado y se sobrescribiría; para generar solo las reglas de un paquete con main.go propio, use -reglas", mainPath)
	}

	rulesPath := filepath.Join(dir, gen.RulesFile)
	if rulesSrc, err := os.ReadFile(rulesPath); err == nil && !generated(rulesSrc) {
		return fmt.Errorf("«%s» no es un fichero generado y se sobrescribiría; elija otro directorio con -o", rulesPath)
	}

	paths, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	for _, path := range paths {
		if filepath.Base(path) == gen.RulesFile {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.PackageClauseOnly)
		if err != nil {
			return fmt.Errorf("no se puede saber de qué paquete es «%s»: %v", path, err)
		}
		if pkg := f.Name.Name; pkg != "main" && pkg != "main_test" {
			return fmt.Errorf("«%s» es del paquete %s: el transformador generado es un paquete main y no puede ir "+
				"en el directorio de otro paquete; elija otro directorio con -o", path, pkg)
		}
	}

	return nil
}

// generated dice si src es un fichero generado: si empieza por la cabecera
// «// Code generated ».
func generated(src []byte) bool {
	return bytes.HasPrefix(src, []byte("// Code generated "))
}

// moduleRoot devuelve el primer directorio, empezando por dir y subiendo
// hacia la raíz del sistema de ficheros, que contiene un go.mod, y comprueba
// que es el del módulo de html2graph.
func moduleRoot(dir string) (string, error) {
	for d := dir; ; {
		mod := filepath.Join(d, "go.mod")
		if _, err := os.Stat(mod); err == nil {
			path, err := modulePathOf(mod)
			if err != nil {
				return "", err
			}
			if path != modulePath {
				return "", fmt.Errorf("el módulo de «%s» es %s y no %s: -build solo compila dentro del módulo de html2graph", mod, path, modulePath)
			}
			return d, nil
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", fmt.Errorf("no se encuentra go.mod en «%s» ni en sus directorios superiores: "+
				"-build compila dentro del módulo de html2graph; ejecute gen desde su directorio", dir)
		}
		d = parent
	}
}

// modulePathOf devuelve la ruta del módulo que declara el go.mod mod: lo que
// sigue a «module» en su primera línea de esa forma.
func modulePathOf(mod string) (string, error) {
	f, err := os.Open(mod)
	if err != nil {
		return "", fmt.Errorf("no se puede leer «%s»: %v", mod, cause(err))
	}
	defer f.Close()

	s := bufio.NewScanner(f)
	for s.Scan() {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(s.Text()), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`), nil
		}
	}

	return "", fmt.Errorf("«%s» no declara ningún módulo", mod)
}

// build compila el paquete pkg del módulo con raíz root en
// <bin>/munger-<name>, con la extensión de los ejecutables del sistema de
// destino. go build se ejecuta en la raíz del módulo; el directorio bin se
// interpreta, como el resto de rutas de la orden, desde el directorio
// actual. Si falla, el error incluye su salida.
func build(root, pkg, bin, name string) error {
	binAbs, err := filepath.Abs(bin)
	if err != nil {
		return fmt.Errorf("ruta «%s» no válida: %v", bin, err)
	}
	goCmd, err := exec.LookPath("go")
	if err != nil {
		return errors.New("no se encuentra la orden go en el PATH: -build necesita el compilador de Go")
	}

	// La extensión de los ejecutables (.exe en Windows) la dice go env
	// GOEXE, que tiene en cuenta GOOS tanto si es una variable de entorno
	// como si se ha fijado con go env -w.
	goexe := exec.Command(goCmd, "env", "GOEXE")
	goexe.Dir = root
	ext, err := goexe.Output()
	if err != nil {
		return fmt.Errorf("go env GOEXE ha fallado: %v", err)
	}
	exe := "munger-" + name + strings.TrimSpace(string(ext))
	cmd := exec.Command(goCmd, "build", "-o", filepath.Join(binAbs, exe), pkg)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("go build -o %s %s ha fallado (%v):\n%s", filepath.Join(bin, exe), pkg, err, strings.TrimSuffix(string(out), "\n"))
	}

	return nil
}

// cause devuelve la causa de un error del sistema de ficheros sin la ruta,
// que los mensajes ya muestran a su manera.
func cause(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}

	return err
}

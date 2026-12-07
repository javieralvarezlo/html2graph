# Makefile de html2graph.
#
# Objetivos:
#   make build     compila todos los paquetes y genera bin/munger y bin/gen
#   make test      comprueba el formato (sin tocar nada), go vet y los tests
#   make fmtcheck  falla si algún fichero no está formateado con gofmt
#   make vet       solo go vet
#   make fmt       formatea con gofmt los ficheros que lo necesiten
#   make ejemplos  regenera las salidas de ejemplos/ok y de
#                  ejemplos/transformadores y comprueba los mensajes de
#                  ejemplos/error
#   make generate  regenera el código generado: cmd/munger/rules_gen.go
#                  (desde config/todos.json) y transformadores/<nombre>/
#                  (desde cada config/<nombre>.json), sin compilar
#   make transformador CONFIG=config/tablas.json
#                  genera un transformador y lo compila en bin/munger-<nombre>
#   make transformadores
#                  genera y compila todos los de config/ salvo todos.json
#                  (el principal, que compila make build)
#   make validar   valida las salidas esperadas con herramientas externas
#                  (Python con networkx, Graphviz, lxml o xmllint; véase tools/README.md)
#   make matriz    prueba todas las combinaciones de la CLI (necesita bash)
#   make imagenes  dibuja con Graphviz (dot) las salidas DOT de los ejemplos
#                  en ejemplos/imagenes/
#   make dist      binarios de munger, gen y los transformadores generados para
#                  Windows, Linux y macOS en dist/<sistema>-<arquitectura>/
#
# Las recetas usan solo órdenes de Go y funciones de make, para que funcionen
# igual con GNU make en Linux, macOS y Windows.

GO ?= go
BASH ?= bash

# En Windows el intérprete de Python se llama python (python3 suele ser un
# acceso directo a la Microsoft Store); en Linux y macOS, python3. La
# variable OS vale Windows_NT en Windows, también desde Git Bash.
ifeq ($(OS),Windows_NT)
PYTHON ?= python
else
PYTHON ?= python3
endif

.PHONY: all build test vet fmt fmtcheck ejemplos validar matriz dist
.PHONY: generate generar-principal transformador transformadores imagenes

all: test build

# Los binarios se llaman bin/munger y bin/gen en Linux y macOS, y con .exe
# en Windows: GOEXE es la extensión de los ejecutables del sistema.
build:
	$(GO) build ./...
	$(GO) build -o bin/munger$(shell $(GO) env GOEXE) ./cmd/munger
	$(GO) build -o bin/gen$(shell $(GO) env GOEXE) ./cmd/gen

test: fmtcheck vet
	$(GO) test ./...

vet:
	$(GO) vet ./...

# gofmt -w reescribe los ficheros mal formateados y -l muestra cuáles ha
# cambiado; si todos estaban bien formateados, no muestra nada.
fmt:
	gofmt -l -w .

# fmtcheck no modifica nada: gofmt -l lista los ficheros mal formateados y,
# si la lista no está vacía, make se detiene con un error que los nombra.
# Para corregirlos, make fmt.
fmtcheck:
	$(if $(strip $(shell gofmt -l .)),$(error Ficheros sin formatear (ejecute make fmt): $(shell gofmt -l .)),@echo gofmt: OK)

# make ejemplos es una prueba de Go (cmd/munger/ejemplos_test.go) que llama
# a la misma función que la orden munger: con -update escribe con -all los
# siete formatos de cada entrada de ejemplos/ok en ejemplos/ok/salidas/<nombre>/
# y comprueba que cada entrada de ejemplos/error produce el mensaje de su .txt.
# make test hace las mismas comprobaciones sin regenerar nada.
# Además, la prueba de extremo a extremo del generador (cmd/gen) escribe las
# salidas, en los siete formatos, de cada transformador generado sobre los HTML
# de ejemplos/ok en ejemplos/transformadores/<nombre>/<entrada>/.
ejemplos:
	$(GO) test ./cmd/munger -run TestEjemplos -update
	$(GO) test ./cmd/gen -run TestExtremoAExtremo -update

# Configuraciones de los transformadores generados: todas las de config/
# salvo todos.json, que es la del transformador principal (cmd/munger, cuyo
# main.go está escrito a mano y del que solo se generan las reglas). Cada
# config/<nombre>.json produce transformadores/<nombre>/ y bin/munger-<nombre>.
CONFIGS = $(filter-out config/todos.json,$(wildcard config/*.json))
nombre_config = $(basename $(notdir $(1)))
NOMBRES = $(foreach c,$(CONFIGS),$(call nombre_config,$(c)))

# Dos reglas por configuración, como en dist: generar-<nombre> solo genera el
# código y compilar-<nombre> lo genera y lo compila (gen -build).
define regla_transformador
generar-$(call nombre_config,$(1)):
	$$(GO) run ./cmd/gen -config $(1)
compilar-$(call nombre_config,$(1)):
	$$(GO) run ./cmd/gen -config $(1) -build
endef
$(foreach c,$(CONFIGS),$(eval $(call regla_transformador,$(c))))

.PHONY: $(addprefix generar-,$(NOMBRES)) $(addprefix compilar-,$(NOMBRES))

# El principal se regenera con su directiva go:generate (cmd/munger/main.go),
# para que make generate y go generate hagan exactamente lo mismo.
generate: generar-principal $(addprefix generar-,$(NOMBRES))

generar-principal:
	$(GO) generate ./cmd/munger

transformadores: $(addprefix compilar-,$(NOMBRES))

transformador:
	$(if $(CONFIG),,$(error Indique la configuración: make transformador CONFIG=config/tablas.json))
	$(GO) run ./cmd/gen -config $(CONFIG) -build

# make imagenes dibuja en PNG, con la orden dot de Graphviz, la salida DOT de
# cada ejemplo: ejemplos/imagenes/munger-<entrada>.png para las de
# ejemplos/ok/salidas/<entrada>/ y ejemplos/imagenes/<transformador>-<entrada>.png
# para las de ejemplos/transformadores/<transformador>/<entrada>/. Cada imagen
# depende de su .dot, así que solo se vuelven a dibujar las que han cambiado
# (después de make ejemplos, por ejemplo). Graphviz no es necesario para nada
# más: las imágenes están ya en el repositorio.
DOT ?= dot
DOT_MUNGER = $(wildcard ejemplos/ok/salidas/*/*.dot)
DOT_GENERADOS = $(wildcard ejemplos/transformadores/*/*/*.dot)

# imagen da el nombre de la imagen de un .dot: el transformador es munger o
# el tercer componente de la ruta, y la entrada, el nombre del fichero.
imagen = ejemplos/imagenes/$(if $(findstring ejemplos/ok/,$(1)),munger,$(word 3,$(subst /, ,$(1))))-$(notdir $(basename $(1))).png
IMAGENES = $(foreach f,$(DOT_MUNGER) $(DOT_GENERADOS),$(call imagen,$(f)))

imagenes: $(IMAGENES)

define regla_imagen
$(call imagen,$(1)): $(1)
	$$(DOT) -Tpng $(1) -o $$@
endef
$(foreach f,$(DOT_MUNGER) $(DOT_GENERADOS),$(eval $(call regla_imagen,$(f))))

# validar y matriz usan herramientas externas que no son necesarias para
# compilar ni usar munger; son comprobaciones adicionales (tools/README.md).
validar:
	$(PYTHON) tools/validar.py

# En Windows, bash a secas suele ser el de WSL: hay que indicar el de Git for
# Windows (o lanzar make desde Git Bash), p. ej.
# make matriz BASH="C:/Program Files/Git/bin/bash.exe"
matriz:
	"$(BASH)" tools/matriz.sh $(PYTHON)

# Plataformas de make dist, como sistema/arquitectura (valores de GOOS/GOARCH).
# Se puede limitar a una: make dist PLATAFORMAS=windows/amd64
PLATAFORMAS = windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

# Programas de make dist: munger, gen y un munger-<nombre> por cada
# transformador generado que haya en transformadores/.
GENERADOS = $(notdir $(patsubst %/,%,$(wildcard transformadores/*/)))
PROGRAMAS = munger gen $(addprefix munger-,$(GENERADOS))

# paquete da el paquete de Go de un programa.
paquete = $(if $(filter munger,$(1)),./cmd/munger,$(if $(filter gen,$(1)),./cmd/gen,./transformadores/$(patsubst munger-%,%,$(1))))

# binario da el fichero de un programa ($2) para una plataforma ($1):
# dist/<sistema>-<arquitectura>/<programa>, con .exe en Windows.
binario = dist/$(subst /,-,$(1))/$(2)$(if $(findstring windows,$(1)),.exe)
BINARIOS = $(foreach p,$(PLATAFORMAS),$(foreach g,$(PROGRAMAS),$(call binario,$(p),$(g))))

.PHONY: $(BINARIOS)

dist: $(BINARIOS)

# Una regla por plataforma y programa. GOOS, GOARCH y CGO_ENABLED se exportan
# como variables de entorno de la receta, así que no hace falta la sintaxis de
# ningún intérprete (sh o cmd) para fijarlas. -trimpath quita las rutas de esta
# máquina del binario y -s -w, la tabla de símbolos y la información de
# depuración.
define regla_dist
$(call binario,$(1),$(2)): export GOOS = $(word 1,$(subst /, ,$(1)))
$(call binario,$(1),$(2)): export GOARCH = $(word 2,$(subst /, ,$(1)))
$(call binario,$(1),$(2)): export CGO_ENABLED = 0
$(call binario,$(1),$(2)):
	$$(GO) build -trimpath -ldflags="-s -w" -o $$@ $(call paquete,$(2))
endef
$(foreach p,$(PLATAFORMAS),$(foreach g,$(PROGRAMAS),$(eval $(call regla_dist,$(p),$(g)))))

# html2graph

Transformador de documentos HTML o JSON bien formados en grafos. Lee el fichero, construye su árbol (elementos y textos en HTML; objetos, claves, arrays y valores en JSON) y lo escribe como grafo dirigido padre → hijo en uno de siete formatos: Graphviz DOT, GDF, GML (Graph Modelling Language), GraphML, GraphSON, GEXF y CSV.

Es la práctica de la asignatura Generación Automática de Código del Máster en Investigación en Ingeniería de Software (UNED): un *code munger* activo en la terminología de Herrington (*Code Generation in Action*), escrito en Go solo con la biblioteca estándar. El tokenizer y el parser de cada lenguaje de entrada, el modelo, las reglas de transformación y las plantillas de salida están implementados a mano; `go.mod` no tiene dependencias.

```
Fichero ─> Tokenizer ─> Parser ─> Árbol ─> Transformación ─> Aplanado ─> Plantilla ─> Grafo
           (HTML|JSON)  (HTML|JSON)        (reglas)          nodos+aristas  (formato)
```

Incluye además un **generador de transformadores**, `gen`: a partir de una configuración JSON que dice qué hacer con cada categoría de elementos HTML, escribe el código fuente Go de un transformador nuevo con esas reglas incrustadas y lo compila. El transformador generado no sabe que existió una configuración, y su código no se edita: se regenera.

```
config/tablas.json ──> gen ──> transformadores/tablas/{main.go, rules_gen.go} ──> go build ──> bin/munger-tablas
```

El HTML del enunciado, convertido a DOT por `munger` y dibujado con Graphviz:

![Grafo del HTML del enunciado](ejemplos/imagenes/munger-enunciado.png)

## Contenido

1. [Instalación](#instalación) (también [sin Go, con Docker](#sin-go-con-docker))
2. [Uso de munger](#uso-de-munger)
3. [Qué grafo se genera](#qué-grafo-se-genera)
4. [Errores](#errores)
5. [Generador de transformadores](#generador-de-transformadores)
6. [Ver los grafos](#ver-los-grafos)
7. [Órdenes de make](#órdenes-de-make)
8. [Ejemplos y pruebas](#ejemplos-y-pruebas)
9. [Estructura del repositorio](#estructura-del-repositorio)
10. [Limitaciones](#limitaciones)

## Instalación

| Requisito | Para qué | Obligatorio |
|---|---|---|
| Go 1.27 o posterior | Compilar, generar transformadores y ejecutar las pruebas | Sí, salvo que se use un binario ya compilado o [Docker](#sin-go-con-docker) |
| GNU make | Las órdenes abreviadas (`make build`, `make test`…) | No: todas tienen su equivalente con `go` |
| Graphviz | Dibujar los grafos DOT (orden `dot`) | No |
| Gephi y herramientas en el navegador | Ver los demás formatos ([Ver los grafos](#ver-los-grafos)) | No |

Go se instala desde <https://go.dev/dl/>. GNU make viene con las herramientas de desarrollo de Linux y macOS; en Windows, por ejemplo, `winget install ezwinports.make`. El `Makefile` solo usa órdenes de Go y funciones de make, así que funciona igual en `cmd`, PowerShell o un terminal de Linux o macOS.

```
git clone https://github.com/javieralvarezlo/html2graph.git
cd html2graph
make build          # bin/munger y bin/gen (munger.exe y gen.exe en Windows)
make test           # formato, go vet y todas las pruebas: no debe aparecer ningún FAIL
```

Sin make: `go build -o bin/munger ./cmd/munger`, `go build -o bin/gen ./cmd/gen` y `go test ./...`.

### Sin Go, con Docker

Para usar el transformador sin instalar Go basta con [Docker](https://docs.docker.com/get-docker/) (en Windows y macOS, Docker Desktop, que debe estar abierto). El `Dockerfile` del proyecto construye una **imagen que es el propio programa**: `docker build` compila el transformador, y `docker run` lo ejecuta sobre los ficheros de la carpeta actual, con las mismas opciones que `munger`.

**Qué hace el `Dockerfile`.** Construye la imagen en dos etapas:

1. **Compilación.** Parte de la imagen oficial de Go 1.27, copia el código del proyecto (solo `go.mod`, `cmd/`, `internal/`, `config/` y `transformadores/`, según `.dockerignore`) y compila `munger`. Si se indica una configuración con `--build-arg CONFIG=…`, en su lugar ejecuta el generador sobre ella, que escribe el código del transformador y lo compila: la imagen resultante es ese transformador. Un error en la configuración detiene la construcción con el mensaje del generador.
2. **Imagen final.** Una imagen vacía (`scratch`) que solo contiene el ejecutable, de unos pocos MB: ni Go, ni Graphviz, ni el código fuente. Al arrancar ejecuta el programa en `/datos`, donde se monta la carpeta del usuario; sin argumentos, muestra la ayuda.

**1. Construir la imagen**, desde la raíz del proyecto. La primera vez descarga la imagen de Go (unos 300 MB), así que tarda unos minutos; las siguientes, segundos:

```
docker build -t munger .                                                  # munger, el transformador principal
docker build --build-arg CONFIG=config/tablas.json -t munger-tablas .     # el transformador de tablas.json
docker build --build-arg CONFIG=config/texto.json -t munger-texto .       # el de texto.json
docker build --build-arg CONFIG=config/atributos.json -t munger-atributos .  # el de atributos.json
```

Con una configuración propia (sección [Generador de transformadores](#generador-de-transformadores)), se guarda en `config/` y se construye igual: `docker build --build-arg CONFIG=config/mia.json -t munger-mia .`.

**2. Ejecutarla.** `docker run --rm -v <carpeta>:/datos <imagen> <opciones> <fichero>`: `--rm` borra el contenedor al terminar, y `-v` monta la carpeta indicada en `/datos`, de modo que las rutas de entrada y salida son relativas a ella y los ficheros escritos quedan en ella. La forma de escribir la carpeta actual depende del terminal:

| Terminal | Prefijo de cada orden |
|---|---|
| PowerShell | `docker run --rm -v "${PWD}:/datos" munger` |
| `cmd` | `docker run --rm -v "%cd%:/datos" munger` |
| Git Bash | `MSYS_NO_PATHCONV=1 docker run --rm -v "$PWD:/datos" munger` |
| Linux, macOS | `docker run --rm -v "$PWD:/datos" --user "$(id -u):$(id -g)" munger` |

`MSYS_NO_PATHCONV=1` evita que Git Bash convierta `/datos` en una ruta de Windows; `--user` hace que en Linux los ficheros creados sean del usuario y no de `root` (en macOS no hace falta, pero no estorba). Por ejemplo, en PowerShell, desde la raíz del proyecto:

```
docker run --rm -v "${PWD}:/datos" munger                                          # ayuda
docker run --rm -v "${PWD}:/datos" munger ejemplos/ok/enunciado.html               # DOT por la pantalla
docker run --rm -v "${PWD}:/datos" munger -all salidas ejemplos/ok/rico.html       # los siete formatos en salidas/
docker run --rm -v "${PWD}:/datos" munger -out gexf -o anidado.gexf ejemplos/ok/anidado.json
docker run --rm -v "${PWD}:/datos" munger-tablas -all salidas-tablas ejemplos/ok/rico.html
docker run --rm -v "${PWD}:/datos" munger-texto -out graphml -o texto.graphml ejemplos/ok/rico.html
```

Para un documento propio, basta con ejecutar la orden desde la carpeta en la que está: `docker run --rm -v "${PWD}:/datos" munger -all salidas mi-pagina.html`. El contenedor solo ve la carpeta montada, así que la entrada y la salida deben estar dentro de ella.

Los códigos de salida y los mensajes de error son los de `munger` ([Errores](#errores)). Si `docker run` no encuentra un fichero que sí existe, lo habitual es que la orden no se haya lanzado desde la carpeta que lo contiene, o que Docker Desktop no tenga permiso para compartir esa unidad (*Settings → Resources → File sharing*). Las imágenes se borran con `docker rmi munger munger-tablas munger-texto munger-atributos`.

### Ejecutables para otros sistemas

Con Go instalado, `make dist` compila `munger`, el generador `gen` y cada transformador generado (`munger-atributos`, `munger-tablas`, `munger-texto`…) para Windows, Linux y macOS, en x86-64 y ARM64, cada sistema en su carpeta: `dist/windows-amd64/munger.exe`, `dist/linux-arm64/munger-tablas`, `dist/darwin-arm64/gen`… Para uno solo, `make dist PLATAFORMAS=windows/amd64`. Son estáticos: no necesitan Go ni ninguna biblioteca para ejecutarse (salvo `gen -build`, que compila con `go`). En macOS, un binario descargado puede quedar bloqueado por Gatekeeper; se desbloquea con `xattr -d com.apple.quarantine munger`.

## Uso de munger

```
munger [-in tipo] [-out formato] [-o salida] [-all dir] fichero
```

Las opciones van siempre antes del nombre del fichero.

| Opción | Significado | Por defecto |
|---|---|---|
| `-in tipo` | Tipo de entrada: `html` o `json`; si se indica, manda sobre la extensión | Se deduce de la extensión (`.html`, `.htm`, `.json`) |
| `-out formato` | Formato de salida: `csv`, `dot`, `gdf`, `gexf`, `gml`, `graphml` o `graphson` | `dot` |
| `-o salida` | Fichero donde se escribe el grafo | La salida estándar |
| `-all dir` | Escribe los siete formatos en `dir`, que se crea si no existe; no se combina con `-out` ni con `-o` | — |
| `-h` | Ayuda, con ejemplos | — |

| Formato | Extensión con `-all` | Descripción |
|---|---|---|
| `dot` | `.dot` | Graphviz DOT, en UTF-8 |
| `gdf` | `.gdf` | GDF de GUESS, el formato de texto de Gephi |
| `gml` | `.gml` | Graph Modelling Language: ASCII, con los caracteres no ASCII como entidades (`&#233;`). El enunciado lo llama *Geographic Markup Language*, que es otro formato (de datos geográficos); el de grafos es este |
| `graphml` | `.graphml` | GraphML 1.0, válido contra su esquema XSD |
| `gexf` | `.gexf` | GEXF 1.3, válido contra su esquema XSD |
| `graphson` | `.json` | GraphSON 1.0 (TinkerPop 2 / Blueprints) |
| `csv` | `.csv` | Lista de adyacencia de Gephi, separada por `;`; cada nodo es `etiqueta (número)` para que no se fundan los nodos con la misma etiqueta |

Los formatos que admiten datos por nodo (GDF, GML, GraphML, GEXF y GraphSON) llevan, además de la etiqueta, la clase del nodo en el dato `kind`: `element`, `text` o `attribute` en HTML (`attribute` solo con un transformador que pone los atributos como nodos hijos, como `munger-atributos`); `object`, `array`, `key` o `value` en JSON.

Ejemplos:

```
bin/munger ejemplos/ok/enunciado.html                          # DOT por la pantalla
bin/munger -o enunciado.dot ejemplos/ok/enunciado.html
bin/munger -out gexf -o rico.gexf ejemplos/ok/rico.html
bin/munger -out graphml -o anidado.graphml ejemplos/ok/anidado.json
bin/munger -in html -out gml -o pagina.gml pagina.txt          # un HTML propio con otra extensión: -in
bin/munger -all salidas ejemplos/ok/enunciado.html             # salidas/enunciado.{csv,dot,gdf,gexf,gml,graphml,json}
```

Un error en la entrada no escribe nada: el grafo se genera completo en memoria y solo se escribe al final. Tampoco un error al escribir deja ficheros a medias: cada salida se escribe primero en un fichero temporal de su directorio y, cuando están todas, se renombran a sus nombres; si una falla (por ejemplo, porque ya hay un directorio con su nombre), se borran los temporales y no queda ninguna de las de `-all`. El transformador nunca sobrescribe el fichero de entrada (por ejemplo, la salida GraphSON de `-all` para un `.json` en su propio directorio): eso es un error de uso.

**Windows.** Es mejor guardar los grafos con `-o` o `-all` que redirigir con `>`: Windows PowerShell 5.1 guarda lo redirigido en UTF-16, que Graphviz y Gephi no leen como se espera. Con `-o` y `-all` los ficheros son siempre UTF-8 (ASCII, el GML).

```
bin\munger.exe -o enunciado.dot ejemplos\ok\enunciado.html
dot -Tpng enunciado.dot -o enunciado.png
```

## Qué grafo se genera

**HTML.** Cada elemento es un nodo cuya etiqueta es su nombre con sus atributos (`a href="http://www.issi.uned.es"`), y cada texto es un nodo hoja. Los textos se limpian: los espacios seguidos se colapsan en uno, se recortan los extremos y se descartan los textos formados solo por espacios. Los comentarios y el `<!DOCTYPE>` se ignoran. Se reconocen las entidades numéricas (`&#233;`, `&#xE9;`) y las 2125 con nombre de HTML5 terminadas en `;` (`&amp;`, `&nbsp;`, `&euro;`, `&aacute;`…, con la tabla del paquete `html` de Go); una entidad desconocida se deja literal. El documento debe estar bien formado: todas las etiquetas cerradas y bien anidadas, salvo los elementos vacíos (`<br>`, `<img>`…), y un `<` en el texto debe escribirse `&lt;`.

**JSON.** Cada objeto es un nodo `{}` cuyos hijos son sus claves; cada clave tiene como hijo su valor; cada array es un nodo `[]` con sus elementos como hijos. Las cadenas se muestran entre comillas (`"Ana"`) y los números, `true`, `false` y `null` sin ellas, de modo que `"null"` y `null` se distinguen; los números aparecen tal como están escritos. El JSON debe seguir estrictamente RFC 8259: sin comentarios, sin comas finales, con comillas dobles y sin claves repetidas.

## Errores

| Código | Significado |
|---|---|
| 0 | Correcto (también `-h`) |
| 1 | Error en la entrada: fichero inexistente, que no está en UTF-8 o con un carácter de control, error léxico o sintáctico, anidamiento de más de 10 000 niveles, salida que no se puede escribir |
| 2 | Error de uso: opción desconocida, falta el fichero o sobran argumentos, tipo o formato inexistente, extensión desconocida sin `-in`, `-all` con `-o` u `-out`, salida que sobrescribiría la entrada |

Los mensajes van a la salida de error, nunca mezclados con el grafo. Un error en la entrada indica fichero, línea y columna; un error de uso va seguido de una línea que remite a la ayuda:

```
$ bin/munger ejemplos/error/etiquetas-cruzadas.html
munger: ejemplos/error/etiquetas-cruzadas.html:1:7: se esperaba </b> (abierta en 1:4) y se encontró </p>
$ bin/munger ejemplos/error/coma-sobrante.json
munger: ejemplos/error/coma-sobrante.json:3:13: coma sobrante: tras ',' se esperaba otra clave y se encontró '}'
$ bin/munger -out svg ejemplos/ok/enunciado.html
munger: formato de salida «svg» inexistente; formatos disponibles: csv, dot, gdf, gexf, gml, graphml, graphson
Ejecute «munger -h» para ver la ayuda.
```

El transformador no repara un documento mal formado: informa del primer error y termina. `ejemplos/error/` tiene ejemplos de los errores más habituales, léxicos, sintácticos y de uso, cada uno con su mensaje exacto en un `.txt` del mismo nombre; el resto de mensajes los comprueban las pruebas de cada paquete.

## Generador de transformadores

`gen` escribe el código de un transformador nuevo a partir de una configuración JSON y, si se le pide, lo compila. El transformador resultante, `munger-<nombre>`, es un programa independiente con las mismas opciones, formatos y códigos de salida que `munger`; solo cambia qué elementos HTML generan nodo. El repositorio incluye tres: `munger-tablas` (solo la estructura de las tablas), `munger-texto` (la estructura del texto, sin atributos) y `munger-atributos` (enlaces, recursos y texto con formato, con cada atributo como nodo hijo de su elemento). El propio `munger` también usa reglas generadas, desde `config/todos.json`, equivalentes a incluirlo todo.

### Configuración

Solo `nombre` y `categorias` son obligatorios; los demás campos valen por defecto lo mismo que en `munger`.

| Campo | Valor | Por defecto |
|---|---|---|
| `nombre` | Nombre del transformador: minúsculas, cifras y `-`. Da nombre a `transformadores/<nombre>/` y a `munger-<nombre>` | Obligatorio |
| `descripcion` | Texto libre, que se copia en la documentación del código generado | `""` |
| `categorias` | Categoría → lista de etiquetas HTML en minúsculas; una etiqueta solo puede estar en una categoría | Obligatorio |
| `acciones` | Categoría → `incluir` (genera nodo), `ignorar` (desaparece con su contenido) o `aplanar` (desaparece, pero sus hijos pasan a su padre); una categoría sin acción toma la de `otros` | `{}` |
| `otros` | Acción de las etiquetas que no están en ninguna categoría | `"incluir"` |
| `textos` | Si los textos generan nodo | `true` |
| `atributos` | `en_nodo` (en la etiqueta del nodo), `como_hijos` (un nodo hijo por atributo) o `ninguno` | `"en_nodo"` |

Ejemplo, guardado como `config/estructura.json`: solo los elementos, sin textos ni scripts.

```json
{
  "nombre": "estructura",
  "descripcion": "Solo los elementos, sin textos ni scripts",
  "categorias": {"scripts": ["canvas", "noscript", "script"]},
  "acciones": {"scripts": "ignorar"},
  "textos": false
}
```

[`config/README.md`](config/README.md) documenta el formato campo a campo, cada configuración del repositorio con su código generado y su resultado (con imágenes), y todos los errores de configuración. Resumen:

Una configuración puede definir las categorías que quiera. Las del repositorio usan las de `config/todos.json`, con sus mismas etiquetas, y se llaman como su campo `nombre` (lo comprueba `make test`); `todos.json` tiene las catorce categorías. Son las del enunciado, con estos cambios: `kbd` en lugar de la errata `kdb`; añadidas `base`, `hgroup`, `search`, `menu`, `br`, `strong`, `sub`, `audio`, `svg` y `math`, que faltaban; y la categoría «otros» se llama `otros_elementos` para no confundirla con el campo `otros`.

| Categoría | Etiquetas |
|---|---|
| `raiz` | html |
| `metadatos` | link, meta, style, title, base |
| `contenido_raiz` | head, body |
| `seccion` | address, article, aside, footer, header, h1–h6, main, nav, section, hgroup, search |
| `bloque_texto` | blockquote, dd, div, dl, dt, figcaption, figure, hr, li, ol, p, pre, ul, menu |
| `texto_en_linea` | a, abbr, b, bdi, bdo, cite, code, data, dfn, em, i, kbd, mark, q, rb, rp, rt, rtc, ruby, s, samp, small, span, sup, time, u, var, wbr, br, strong, sub |
| `multimedia` | area, img, map, track, video, audio |
| `incrustado` | embed, object, param, iframe, picture, source, svg, math |
| `scripts` | canvas, noscript, script |
| `edicion` | del, ins |
| `tablas` | caption, col, colgroup, table, tbody, td, tfoot, th, thead, tr |
| `formularios` | button, datalist, fieldset, form, input, label, legend, meter, optgroup, option, output, progress, select, textarea |
| `interactivos` | details, dialog, summary |
| `otros_elementos` | slot, template, abstract, acronym, arg, applet |

### Generar, compilar y usar

```
make transformador CONFIG=config/estructura.json   # genera transformadores/estructura/ y compila bin/munger-estructura
make transformadores                               # todos los de config/ salvo todos.json
make generate                                      # regenera todo el código generado, sin compilar
bin/munger-estructura ejemplos/ok/enunciado.html   # mismas opciones que munger
```

Sin make, `go run ./cmd/gen` con estas opciones:

```
gen -config fichero.json [-o dir] [-reglas] [-build] [-bin dir]
```

| Opción | Significado | Por defecto |
|---|---|---|
| `-config fichero` | La configuración | Obligatoria |
| `-o dir` | Directorio del paquete que se genera; no puede ser el de otro paquete | `transformadores/<nombre>` en la raíz del proyecto, desde cualquier subdirectorio |
| `-reglas` | Genera solo `rules_gen.go`, para un paquete con `main.go` escrito a mano (el transformador principal: `-o cmd/munger`); no se combina con `-build` | — |
| `-build` | Después de generar, compila en `<bin>/munger-<nombre>` | — |
| `-bin dir` | Directorio del binario de `-build` | `bin` en la raíz del proyecto |

`gen` puede usarse como `bin/gen` (lo compila `make build`) o con `go run ./cmd/gen`. `-build` necesita la orden `go` y ejecutarse dentro del proyecto: el código generado usa sus paquetes internos. Las reglas solo se aplican a los elementos HTML; un JSON da el mismo grafo con cualquier transformador.

Una configuración errónea se rechaza antes de escribir nada, con fichero, línea y columna:

```
$ go run ./cmd/gen -config config/error/etiqueta-repetida.json
gen: config/error/etiqueta-repetida.json:5:34: etiqueta "td" repetida: ya está en la categoría "tablas" (4:31) y no puede estar también en "bloque_texto"
exit status 1
```

La última línea la escribe `go run`, que informa así del código de salida del programa; con `bin/gen` no aparece.

Un campo mal escrito sugiere el correcto (`campo "atirbutos" desconocido: ¿quería decir "atributos"?`). `config/error/` tiene un ejemplo de cada error con su mensaje.

El código generado empieza por `// Code generated by html2graph/cmd/gen from config/<fichero>.json; DO NOT EDIT.`, con la ruta de la configuración desde la raíz del proyecto (o completa, si está fuera): para cambiar un transformador se cambia su configuración y se regenera. La misma configuración produce siempre los mismos bytes, y `make test` falla si el código guardado no es el que se generaría desde la configuración que nombra su cabecera. `gen` no escribe nunca en el directorio de otro paquete ni sobre un `main.go` o `rules_gen.go` que no sean generados.

## Ver los grafos

| Formato | Herramienta | Dónde |
|---|---|---|
| DOT | Graphviz (`dot -Tpng fichero.dot -o fichero.png`) o [GraphvizOnline](https://dreampuf.github.io/GraphvizOnline/) | Escritorio o navegador |
| GEXF, GraphML | [Gephi Lite](https://lite.gephi.org/) o [Retina](https://ouestware.gitlab.io/retina/1.0.0-beta.6/) | Navegador |
| GML, GDF, CSV (y los anteriores) | [Gephi](https://gephi.org/) (también en <https://github.com/gephi/gephi/releases>) | Escritorio |
| GraphSON | [JSON Crack](https://jsoncrack.com/) o el visor de JSON de Firefox | Navegador |

Las herramientas del navegador pueden abrir directamente un fichero publicado: GraphvizOnline con `?url=`, Gephi Lite con `?file=` y Retina con `#/graph/?url=`. Por ejemplo, el grafo del enunciado en GraphvizOnline:
<https://dreampuf.github.io/GraphvizOnline/?url=https://raw.githubusercontent.com/javieralvarezlo/html2graph/refs/heads/main/ejemplos/ok/salidas/enunciado/enunciado.dot>,
y el del JSON anidado en Gephi Lite:
<https://lite.gephi.org/?file=https://raw.githubusercontent.com/javieralvarezlo/html2graph/refs/heads/main/ejemplos/ok/salidas/anidado/anidado.gexf>.

**Graphviz** dibuja el árbol de arriba abajo sin ajustar nada. **Gephi y Gephi Lite** abren los nodos en posiciones al azar: hay que aplicar una distribución (ForceAtlas 2 con *Adjust sizes* / *Evitar solapamientos* y un *Scaling* de 5 a 15), colorear por partición de `kind` y mostrar las etiquetas (botón «T» en Gephi). El resultado es una red, no un árbol por niveles: sus distribuciones son por fuerzas. Para el CSV, que no lleva `kind`, se puede colorear por grado de salida.

Lo que algunas herramientas muestran de forma distinta a como está escrito, sin que el fichero esté mal:

- **GML en Gephi:** las entidades sin decodificar (`&#237;`, `&quot;`). GML es ASCII por definición; solo networkx las decodifica. Para ver acentos, GraphML o GEXF.
- **GDF en Gephi:** las barras de los escapes (`\'`) y ninguna etiqueta en el valor `null`.
- **CSV en Gephi:** el número entre paréntesis de cada nodo.
- **Emojis en Gephi:** un cuadrado, por la fuente; Gephi Lite los muestra.
- **Gephi Lite:** a veces el aviso `Sigma: could not find a suitable program for node type "image"`, sin consecuencias.
- **GraphSON:** ninguna herramienta actual lo dibuja como grafo; JSON Crack muestra el documento (`mode`, `vertices`, `edges`).
- **yEd Live:** no lee GML y no muestra las etiquetas de un GraphML estándar (solo lee las de la extensión propia de yWorks).

## Órdenes de make

| Orden | Qué hace | Sin make |
|---|---|---|
| `make` | `make test` y `make build` | — |
| `make build` | Compila todo y genera `bin/munger` y `bin/gen` | `go build ./...`, `go build -o bin/munger ./cmd/munger` y `go build -o bin/gen ./cmd/gen` |
| `make test` | Formato (sin modificar nada), `go vet` y todas las pruebas | `gofmt -l .`, `go vet ./...`, `go test ./...` |
| `make fmt` | Formatea el código con `gofmt` | `gofmt -l -w .` |
| `make ejemplos` | Regenera las salidas de `ejemplos/ok/` y `ejemplos/transformadores/` y comprueba los mensajes de `ejemplos/error/` | `go test ./cmd/munger -run TestEjemplos -update` y `go test ./cmd/gen -run TestExtremoAExtremo -update` |
| `make generate` | Regenera `cmd/munger/rules_gen.go` y `transformadores/`, sin compilar | `go generate ./cmd/munger` y `go run ./cmd/gen -config config/<nombre>.json` |
| `make transformador CONFIG=config/x.json` | Genera y compila un transformador | `go run ./cmd/gen -config config/x.json -build` |
| `make transformadores` | Genera y compila todos los de `config/` salvo `todos.json` | Lo anterior por cada configuración |
| `make imagenes` | Dibuja con Graphviz las salidas DOT de los ejemplos en `ejemplos/imagenes/`: las que tienen el `.dot` más reciente que la imagen, que tras clonar o tras `make ejemplos` son todas (el resultado es el mismo) | `dot -Tpng fichero.dot -o fichero.png` por cada una |
| `make dist` | Binarios de `munger`, `gen` y los transformadores generados para Windows, Linux y macOS en `dist/<sistema>-<arquitectura>/` | `go build` con `GOOS` y `GOARCH` |
| `make validar`, `make matriz` | Validación externa opcional (Graphviz, networkx, esquemas XSD); véase [tools/README.md](tools/README.md) | `python3 tools/validar.py` (`python` en Windows), `bash tools/matriz.sh` |

## Ejemplos y pruebas

- `ejemplos/ok/`: tres entradas correctas (`enunciado.html`, el HTML del enunciado; `rico.html`, con tabla, lista, formulario, imagen, elementos vacíos y entidades; `anidado.json`, con objetos, arrays y todos los tipos de valor) y, en `ejemplos/ok/salidas/<nombre>/`, sus salidas en los siete formatos.
- `ejemplos/transformadores/<transformador>/<entrada>/`: las salidas de `munger-atributos`, `munger-tablas` y `munger-texto`, en los siete formatos, para `enunciado.html` y `rico.html` (con un documento JSON darían lo mismo que `munger`: las reglas solo se aplican a HTML).
- `ejemplos/imagenes/`: el DOT de cada ejemplo dibujado con Graphviz: `munger-<entrada>.png` y `<transformador>-<entrada>.png` (`make imagenes`).
- `ejemplos/error/`: entradas erróneas, una por caso, con su mensaje esperado en un `.txt` (y, si es un error de la orden, un `.args` con las opciones).
- `config/error/`: una configuración errónea por cada error de configuración, con su mensaje.
- `internal/writer/testdata/<caso>/`: casos que ponen a prueba el escapado de cada formato (caracteres especiales, homónimos, etiquetas largas, saltos de línea, un solo nodo, JSON) con sus salidas esperadas.

`make test` comprueba, entre otras cosas, que las salidas coinciden byte a byte con las guardadas, que cada error da exactamente su mensaje, que las reglas generadas para `munger` equivalen a incluirlo todo, que el código generado está al día y es determinista, y, de extremo a extremo, que los transformadores generados compilan y producen sus salidas. Si un cambio de las salidas es intencionado, `make ejemplos` las regenera; los `.txt` de los errores no se regeneran nunca.

`make validar` y `make matriz` (en `tools/`) comprueban además las salidas con programas ajenos al proyecto: Graphviz, networkx, los esquemas XSD de GraphML y GEXF y emulaciones de los importadores de Gephi. Necesitan Python y se describen en [tools/README.md](tools/README.md).

## Estructura del repositorio

| Directorio | Contenido |
|---|---|
| `cmd/munger/` | El transformador principal: `main.go` y sus reglas generadas desde `config/todos.json` (`rules_gen.go`) |
| `cmd/gen/` | El generador de transformadores |
| `internal/cli/` | La línea de órdenes, común a todos los transformadores |
| `internal/genconfig/`, `internal/gen/` | Lectura y validación de la configuración, y generación del código con plantillas |
| `internal/token/` | Token común, lector UTF-8 con posiciones y error con línea y columna |
| `internal/htmltok/`, `internal/jsontok/` | Tokenizers de HTML (máquina de estados) y JSON |
| `internal/parser/` | Parsers de HTML y JSON, con pila, que producen el árbol |
| `internal/model/` | Árbol, aplanado a grafo y escritura del árbol para pruebas |
| `internal/rules/`, `internal/transform/` | Qué genera nodo (política) y cómo se reescribe el árbol (mecanismo) |
| `internal/writer/` | Una plantilla `text/template` por formato y sus funciones de escapado |
| `config/` | Configuraciones del generador, su documentación (`README.md`) y, en `error/`, configuraciones erróneas con su mensaje |
| `transformadores/` | Código generado de cada transformador; no se edita |
| `ejemplos/` | Entradas correctas con sus salidas, salidas de los transformadores generados, imágenes y entradas erróneas con su mensaje |
| `Dockerfile` | Imagen de un transformador (`munger` o el de una configuración), para usarlo sin instalar Go |
| `tools/` | Validación externa opcional |

## Limitaciones

- La entrada debe estar bien formada; no se repara el HTML real como hacen los navegadores. Tras `<!` solo se admiten comentarios y `<!DOCTYPE>` (no CDATA ni `<?xml …?>`).
- `<script>` y `<style>` no tienen trato especial: su contenido no puede contener `<`.
- Los textos se colapsan también dentro de `<pre>` y `<textarea>`.
- Las reglas del generador deciden solo por el nombre de la etiqueta, no por sus atributos ni por su contexto, y solo se aplican a HTML.
- Un documento no puede tener más de 10 000 elementos (o objetos y arrays JSON) abiertos a la vez: las etapas que recorren el árbol son recursivas, y con millones de niveles agotarían la pila. Ningún documento real se acerca.
- Los mensajes internos del paquete `flag` de Go para opciones desconocidas o sin valor aparecen en inglés dentro de «opción incorrecta: …», y también las causas que da el sistema operativo al no poder leer o escribir un fichero (`no such file or directory`, `permission denied`).

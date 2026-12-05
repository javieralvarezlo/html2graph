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

## Contenido

1. [Instalación](#instalación)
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
| Go 1.27 o posterior | Compilar, generar transformadores y ejecutar las pruebas | Sí, salvo que se use un binario ya compilado |
| GNU make | Las órdenes abreviadas (`make build`, `make test`…) | No: todas tienen su equivalente con `go` |
| Graphviz | Dibujar los grafos DOT (orden `dot`) | No |
| Gephi y herramientas en el navegador | Ver los demás formatos ([Ver los grafos](#ver-los-grafos)) | No |

Go se instala desde <https://go.dev/dl/>. GNU make viene con las herramientas de desarrollo de Linux y macOS; en Windows, por ejemplo, `winget install ezwinports.make`. El `Makefile` solo usa órdenes de Go y funciones de make, así que funciona igual en `cmd`, PowerShell o un terminal de Linux o macOS.

```
git clone https://github.com/javieralvarezlo/html2graph.git
cd html2graph
make build          # bin/munger (bin/munger.exe en Windows)
make test           # formato, go vet y todas las pruebas: no debe aparecer ningún FAIL
```

Sin make: `go build -o bin/munger ./cmd/munger` y `go test ./...`.

`make dist` compila `munger` para Windows, Linux y macOS, en x86-64 y ARM64, y deja los seis ejecutables en `dist/` (`munger-windows-amd64.exe`, `munger-linux-arm64`, `munger-darwin-arm64`…). Son estáticos: no necesitan Go ni ninguna biblioteca para ejecutarse. En macOS, un binario descargado puede quedar bloqueado por Gatekeeper; se desbloquea con `xattr -d com.apple.quarantine munger-darwin-arm64`.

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
| `gml` | `.gml` | Graph Modelling Language: ASCII, con los caracteres no ASCII como entidades (`&#233;`) |
| `graphml` | `.graphml` | GraphML 1.0, válido contra su esquema XSD |
| `gexf` | `.gexf` | GEXF 1.3, válido contra su esquema XSD |
| `graphson` | `.json` | GraphSON 1.0 (TinkerPop 2 / Blueprints) |
| `csv` | `.csv` | Lista de adyacencia de Gephi, separada por `;`; cada nodo es `etiqueta (número)` para que no se fundan los nodos con la misma etiqueta |

Los formatos que admiten datos por nodo (GDF, GML, GraphML, GEXF y GraphSON) llevan, además de la etiqueta, la clase del nodo en el dato `kind`: `element` o `text` en HTML; `object`, `array`, `key` o `value` en JSON.

Ejemplos:

```
bin/munger ejemplos/ok/enunciado.html                          # DOT por la pantalla
bin/munger -o enunciado.dot ejemplos/ok/enunciado.html
bin/munger -out gexf -o rico.gexf ejemplos/ok/rico.html
bin/munger -out graphml -o anidado.graphml ejemplos/ok/anidado.json
bin/munger -in html -out gml -o pagina.gml pagina.txt          # extensión desconocida: -in
bin/munger -all salidas ejemplos/ok/enunciado.html             # salidas/enunciado.{csv,dot,gdf,gexf,gml,graphml,json}
```

Si se produce cualquier error, no se escribe nada: el grafo se genera completo en memoria y solo se escribe al final. El transformador nunca sobrescribe el fichero de entrada (por ejemplo, la salida GraphSON de `-all` para un `.json` en su propio directorio): eso es un error de uso.

**Windows.** Es mejor guardar los grafos con `-o` o `-all` que redirigir con `>`: Windows PowerShell 5.1 guarda lo redirigido en UTF-16, que Graphviz y Gephi no leen como se espera. Con `-o` y `-all` los ficheros son siempre UTF-8 (ASCII, el GML).

```
bin\munger.exe -o enunciado.dot ejemplos\ok\enunciado.html
dot -Tpng enunciado.dot -o enunciado.png
```

## Qué grafo se genera

**HTML.** Cada elemento es un nodo cuya etiqueta es su nombre con sus atributos (`a href="http://www.issi.uned.es"`), y cada texto es un nodo hoja. Los textos se limpian: los espacios seguidos se colapsan en uno, se recortan los extremos y se descartan los textos formados solo por espacios. Los comentarios y el `<!DOCTYPE>` se ignoran. Se reconocen las entidades numéricas y seis con nombre (`&amp;`, `&lt;`, `&gt;`, `&quot;`, `&apos;`, `&nbsp;`); una entidad desconocida se deja literal. El documento debe estar bien formado: todas las etiquetas cerradas y bien anidadas, salvo los elementos vacíos (`<br>`, `<img>`…), y un `<` en el texto debe escribirse `&lt;`.

**JSON.** Cada objeto es un nodo `{}` cuyos hijos son sus claves; cada clave tiene como hijo su valor; cada array es un nodo `[]` con sus elementos como hijos. Las cadenas se muestran entre comillas (`"Ana"`) y los números, `true`, `false` y `null` sin ellas, de modo que `"null"` y `null` se distinguen; los números aparecen tal como están escritos. El JSON debe seguir estrictamente RFC 8259: sin comentarios, sin comas finales, con comillas dobles y sin claves repetidas.

## Errores

| Código | Significado |
|---|---|
| 0 | Correcto (también `-h`) |
| 1 | Error en la entrada: fichero inexistente, que no está en UTF-8 o con un carácter de control, error léxico o sintáctico, salida que no se puede escribir |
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

El transformador no repara un documento mal formado: informa del primer error y termina. `ejemplos/error/` tiene un ejemplo de cada error con su mensaje exacto en un `.txt` del mismo nombre.

## Generador de transformadores

`gen` escribe el código de un transformador nuevo a partir de una configuración JSON y, si se le pide, lo compila. El transformador resultante, `munger-<nombre>`, es un programa independiente con las mismas opciones, formatos y códigos de salida que `munger`; solo cambia qué elementos HTML generan nodo. El repositorio incluye dos: `munger-tablas` (solo la estructura de las tablas) y `munger-texto` (la estructura del texto, sin atributos). El propio `munger` también usa reglas generadas, desde `config/todos.json`, equivalentes a incluirlo todo.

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

Las configuraciones de `config/` se llaman como su campo `nombre` y usan las catorce categorías de `config/todos.json` con sus mismas etiquetas (lo comprueba `make test`). Son las del enunciado, con estos cambios: `kbd` en lugar de la errata `kdb`; añadidas `base`, `hgroup`, `search`, `menu`, `br`, `strong`, `sub`, `audio`, `svg` y `math`, que faltaban; y la categoría «otros» se llama `otros_elementos` para no confundirla con el campo `otros`.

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
| `-o dir` | Directorio del paquete que se genera | `transformadores/<nombre>` |
| `-reglas` | Genera solo `rules_gen.go`, para un paquete con `main.go` escrito a mano (el transformador principal: `-o cmd/munger`); no se combina con `-build` | — |
| `-build` | Después de generar, compila en `<bin>/munger-<nombre>` | — |
| `-bin dir` | Directorio del binario de `-build` | `bin` |

`-build` necesita la orden `go` y ejecutarse dentro del proyecto: el código generado usa sus paquetes internos. Las reglas solo se aplican a los elementos HTML; un JSON da el mismo grafo con cualquier transformador.

Una configuración errónea se rechaza antes de escribir nada, con fichero, línea y columna:

```
$ go run ./cmd/gen -config config/error/etiqueta-repetida.json
gen: config/error/etiqueta-repetida.json:5:34: etiqueta "td" repetida: ya está en la categoría "tablas" (4:31) y no puede estar también en "bloque_texto"
```

Un campo mal escrito sugiere el correcto (`campo "atirbutos" desconocido: ¿quería decir "atributos"?`). `config/error/` tiene un ejemplo de cada error con su mensaje.

El código generado empieza por `// Code generated by html2graph/cmd/gen from config/<fichero>.json; DO NOT EDIT.`: para cambiar un transformador se cambia su configuración y se regenera. La misma configuración produce siempre los mismos bytes, y `make test` falla si el código guardado no es el que se generaría.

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
| `make build` | Compila todo y genera `bin/munger` | `go build ./...` y `go build -o bin/munger ./cmd/munger` |
| `make test` | Formato (sin modificar nada), `go vet` y todas las pruebas | `gofmt -l .`, `go vet ./...`, `go test ./...` |
| `make fmt` | Formatea el código con `gofmt` | `gofmt -l -w .` |
| `make ejemplos` | Regenera las salidas de `ejemplos/ok/` y `ejemplos/transformadores/` y comprueba los mensajes de `ejemplos/error/` | `go test ./cmd/munger -run TestEjemplos -update` y `go test ./cmd/gen -run TestExtremoAExtremo -update` |
| `make generate` | Regenera `cmd/munger/rules_gen.go` y `transformadores/`, sin compilar | `go generate ./cmd/munger` y `go run ./cmd/gen -config config/<nombre>.json` |
| `make transformador CONFIG=config/x.json` | Genera y compila un transformador | `go run ./cmd/gen -config config/x.json -build` |
| `make transformadores` | Genera y compila todos los de `config/` salvo `todos.json` | Lo anterior por cada configuración |
| `make dist` | Binarios de `munger` para Windows, Linux y macOS en `dist/` | `go build` con `GOOS` y `GOARCH` |
| `make validar`, `make matriz` | Validación externa opcional (Graphviz, networkx, esquemas XSD); véase [tools/README.md](tools/README.md) | `python tools/validar.py`, `bash tools/matriz.sh` |

## Ejemplos y pruebas

- `ejemplos/ok/`: tres entradas correctas (`enunciado.html`, el HTML del enunciado; `rico.html`, con tabla, lista, formulario, imagen, elementos vacíos y entidades; `anidado.json`, con objetos, arrays y todos los tipos de valor) y, en `ejemplos/ok/salidas/<nombre>/`, sus salidas en los siete formatos.
- `ejemplos/transformadores/`: la salida DOT de `munger-tablas` y `munger-texto` para `rico.html`.
- `ejemplos/error/`: una entrada errónea por caso con su mensaje esperado en un `.txt` (y, si es un error de la orden, un `.args` con las opciones).
- `config/error/`: una configuración errónea por caso con su mensaje.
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
| `config/` | Configuraciones del generador y, en `error/`, configuraciones erróneas con su mensaje |
| `transformadores/` | Código generado de cada transformador; no se edita |
| `ejemplos/` | Entradas correctas con sus salidas, salidas de los transformadores generados y entradas erróneas con su mensaje |
| `tools/` | Validación externa opcional |

## Limitaciones

- La entrada debe estar bien formada; no se repara el HTML real como hacen los navegadores. Tras `<!` solo se admiten comentarios y `<!DOCTYPE>` (no CDATA ni `<?xml …?>`).
- `<script>` y `<style>` no tienen trato especial: su contenido no puede contener `<`.
- Los textos se colapsan también dentro de `<pre>` y `<textarea>`.
- Las reglas del generador deciden solo por el nombre de la etiqueta, no por sus atributos ni por su contexto, y solo se aplican a HTML.
- Los mensajes internos del paquete `flag` de Go para opciones desconocidas o sin valor aparecen en inglés dentro de «opción incorrecta: …».

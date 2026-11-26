# Community 360 · Fase 2: ETL en Go hacia Couchbase Capella

Implementa la Fase 2 del miniproyecto: limpieza, transformación y carga de los CSV de la comunidad
en Couchbase Capella, según el diseño entregado en la Fase 1 (Go + Capella).

## Estructura

```
cmd/etl/            programa principal (orquesta lectura, reglas, salidas, carga y verificación)
internal/reglas/    normalización de fechas, números, booleanos, categorías y detección geográfica
internal/etl/       procesamiento de usuarios e interacciones, privacidad, duplicados y archivos
internal/capella/   conexión TLS con el SDK oficial gocb v2, upsert concurrente y verificación SQL++
data/raw/           CSV originales (solo lectura)
data/clean/         usuarios_depurados.csv, usuarios_documentos.json, interacciones_depuradas.csv
data/rejected/      cuarentena_usuarios.csv, cuarentena_interacciones.csv (con motivo)
data/bitacora/      <lote>.json y ultima.json: recibidos, aceptados, transformados, rechazados, calidad
docs/capella_esquema.sql  colecciones, índices y consultas de verificación para la consola
```

## Reglas aplicadas (las 8 etapas del enunciado)

1. **Duplicados.** Copia exacta: se conserva una y se registra. Mismo id con datos distintos o mismo alias
   con distinto id: no se fusiona, todas las copias van a cuarentena.
2. **Vacíos.** `NA`, `null`, `-`, `?` y similares pasan a ausente. Las coordenadas ausentes nunca se vuelven 0.
3. **Estandarización.** Fechas a `AAAA-MM-DD` (y `AAAA-MM-DDTHH:MM:SS` en interacciones), plataformas,
   estatus y tipos de interacción a valores canónicos. Las categorías con `/` no se dividen.
4. **Tipos.** Enteros no negativos, sentimiento en [-1, 1], booleanos, coordenadas en rango.
5. **Referencias.** Cada interacción debe apuntar a un usuario aceptado; si no, va a cuarentena.
6. **Privacidad.** Con `consentimiento_datos = no` se eliminan país, estado, ciudad, latitud, longitud y
   zona horaria. En interacciones se quitan columnas geográficas y se envía a cuarentena todo texto que
   mencione un lugar. La cuarentena y la bitácora también se enmascaran.
7. **Archivos depurados** en `data/clean` y `data/rejected`.
8. **Carga en Capella** con upsert (repetible), primero usuarios y después interacciones. Si una escritura
   falla, la carga se detiene. Al final se verifica con SQL++ que los conteos del lote coincidan.

## Uso

```bash
go test ./...                     # pruebas unitarias y de regresión
go run ./cmd/etl -sin-carga       # solo archivos depurados, cuarentena y bitácora
cp .env.example .env              # completar credenciales de Capella
go run ./cmd/etl                  # procesa y carga en Capella
```

Coloca `comunidad_virtual_interacciones_1000.csv` en `data/raw/` antes de la carga definitiva.

## Preparar Capella (una sola vez)

1. Crear cuenta en cloud.couchbase.com y un clúster **Free Tier**.
2. Crear el bucket `community360`. Ejecutar `docs/capella_esquema.sql` en *Data Tools > Query*.
3. En *Settings > Cluster Access* crear una credencial de base de datos con lectura y escritura sobre el bucket.
4. En *Settings > Networking > Allowed IP Addresses* agregar tu IP actual.
5. Copiar la cadena de *Connect* (`couchbases://...`) y la credencial en `.env`. El archivo `.env` no se sube a git.

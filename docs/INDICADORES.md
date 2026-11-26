# Indicadores de Community 360

Todos salen de Capella al momento de la consulta. No hay valores fijos en el código del servidor ni del navegador.
Sea U el conjunto de usuarios del padrón e I el de interacciones aceptadas. `f` es la fecha de referencia.

## Fecha de referencia y estatus
- f = max(ultima_actividad) en U. Hoy vale 2026-11-09. No se usa la fecha del sistema: los datos son una foto.
- dias(u) = f − ultima_actividad(u), en días naturales.
- Hallazgo comprobado con los 1068 usuarios: activo ⇔ 0–14, en_riesgo ⇔ 15–60, inactivo ⇔ más de 60 días.
  `estatus` se toma del archivo. La regla se verifica en cada consulta y se informa `estatus_incongruentes`.

## Padrón (REST)
| Indicador | Definición |
|---|---|
| tasa_riesgo | usuarios con estatus en_riesgo / total de usuarios |
| tasa_inactividad | usuarios con estatus inactivo / total de usuarios |
| tasa_consentimiento | usuarios con consentimiento / total |
| mensajes_30d: mediana, media, p95, total | Se muestra la mediana: la media la arrastra un atípico (817 mensajes). p95 por rango más cercano: elemento ⌈0.95·n⌉ |
| por dimensión (plataforma, interés, edad) | total, activo, en_riesgo, inactivo y tasa_riesgo = en_riesgo/total de ese grupo |
| altas mensuales | usuarios por mes de fecha_ingreso, con meses sin altas en 0. El mes de f va marcado `parcial` |
| riesgo plataforma × interés | en_riesgo / n por celda. Si n < 10, tasa = null ("muestra insuficiente") |
| geografía | solo con consentimiento y coordenadas. Se agrupa por ciudad, centroide a 2 decimales, y se suprimen ciudades con n < 5 |
| próximos a inactivo | en_riesgo ordenados por dias desc. dias_restantes = 61 − dias. Es regla observada, no predicción |

## Interacciones (WebSocket y REST)
| Indicador | Definición |
|---|---|
| total | \|I\| |
| participantes | usuarios distintos en I |
| interacciones_por_participante | total / participantes (0 si no hay) |
| cobertura_padron | participantes / \|U\| |
| sentimiento_promedio | media de sentimiento sobre las que lo tienen (`n_sentimiento`); null si ninguna |
| sentimiento: negativo, neutro, positivo | s < 0, s = 0, s > 0. tasa = conteo / n_sentimiento |
| por tipo, plataforma, tema | conteo; por tema también sentimiento medio y n |
| etiquetas | número de interacciones que llevan la etiqueta (una interacción cuenta una vez por etiqueta, así que la suma puede exceder el total) |
| mapa de calor | conteo por día (0 = lunes … 6 = domingo) y hora, en UTC−6 (America/Merida, sin horario de verano). 168 celdas; suman el total |
| serie diaria | conteo por día local entre la primera y la última, incluidos los días en 0 |
| participación por estatus | participantes con ese estatus / usuarios del padrón con ese estatus |

## Calidad del lote
- lote = max(lote_etl) en U. aceptadas_lote = interacciones con ese lote que siguen en la base.
- cuarentena = registros de ese lote por motivo. Las 793 son referencias a usuarios fuera del padrón (79.3 % de 1000).
- **Limitación que el dashboard muestra siempre:** los indicadores de interacciones describen 207 de 1000 registros.
  No representan a toda la comunidad.

## Consistencia
Cada alta, cambio o baja se confirma en Capella y luego se recalcula todo con una sola lectura SQL++ `request_plus`.
No se suman ni restan contadores en el navegador, así que editar y borrar no desajusta los totales.
`cmd/verificar` compara estos valores contra agregaciones SQL++ independientes.

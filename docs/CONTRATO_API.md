# Contrato API v1 — Community 360
Base `/api/v1`. JSON UTF-8. Error: `{"error":{"codigo":"...","mensaje":"...","campos":{"campo":"motivo"}},"request_id":"..."}`.
Códigos: 400 JSON malformado, 401, 403, 404, 405, 409, 412, 413, 415, 422 validación, 429 (con Retry-After), 500, 503.

## Sesión
Navegador: cookie HttpOnly (el JS nunca ve el token; PROHIBIDO localStorage/sessionStorage para sesión).
- POST /auth/login `{usuario,password}` → 200 `{usuario,rol,expira_en}` + cookie (solo lectura).
- POST /auth/token `{usuario,password}` → 200 `{token,tipo:"Bearer",rol,expira_en}` (Postman; sin cookie).
- POST /auth/logout → 204. Invalida en servidor y cierra sus WebSocket.
- GET /auth/me → 200 `{usuario,rol,expira_en}` | 401.
Roles: analista (lectura), operador (lectura y, SOLO con Bearer, escritura). Con cookie nunca se escribe → 403.

## Históricos GET (envoltura: `{data, meta:{fuente:"capella",generado_en,fecha_referencia,ms}}`)
- /estadisticas/resumen → data `{total,activos,en_riesgo,inactivos,tasa_riesgo,tasa_inactividad,con_consentimiento,sin_consentimiento,tasa_consentimiento,artistas,sentimiento_promedio,mensajes_30d:{mediana,media,p95,total},estatus_incongruentes}`
- /estadisticas/dimension/{plataforma|interes|edad} → `[{etiqueta,total,activo,en_riesgo,inactivo,tasa_riesgo}]`
- /estadisticas/altas-mensuales → `[{mes:"2026-11",total,parcial}]`
- /estadisticas/riesgo-matriz → `{filas:[plataforma],columnas:[interes],celdas:[{plataforma,interes,n,en_riesgo,tasa|null}],n_minimo:10}`
- /estadisticas/geo → `{ciudades:[{pais,estado,ciudad,latitud,longitud,total}],ubicados,sin_coordenadas,sin_consentimiento,suprimidos,k:5}`
- /estadisticas/proximos-inactivos?limit=10 (1..50) → `[{id_usuario,plataforma,interes,dias,dias_restantes}]`
- /estadisticas/calidad → `{lote,usuarios,interacciones_recibidas,aceptadas,cuarentena,tasa_cuarentena,motivos:[{motivo,total}]}`
- /estadisticas/interacciones → mismos `indicadores` del WebSocket.
Tasas en 0..1.

## Interacciones
- GET /interacciones?tipo&plataforma&tema&id_usuario&desde&hasta&page=1&limit=20 → `{data:[resumen],page,limit,total}`
- GET /interacciones/{id} → interacción + ETag
- POST /interacciones → 201 + Location. PUT /interacciones/{id} → 200. PATCH → 200. DELETE → 204.
- Cuerpo: `{id_usuario,fecha_hora(RFC3339),plataforma,tipo_interaccion,tema,contenido?,sentimiento?,etiquetas?,idioma?,dispositivo?,reacciones_recibidas?}`. Campos extra → 422. If-Match opcional → 412.
- tipo_interaccion: mensaje|comentario|encuesta|reaccion|rsvp_evento|otro. plataforma: Telegram|Discord|TikTok|Instagram|Facebook|Twitter/X.
- Privacidad: si el usuario no consintió y el texto/tema/etiquetas mencionan un lugar → 422. No se aceptan campos geográficos.

## WebSocket GET /ws (misma cookie u Authorization Bearer; nunca token en la URL)
Servidor: `{tipo:"snapshot"|"interaccion.creada"|"interaccion.actualizada"|"interaccion.eliminada",evento?:{id_interaccion,tipo_interaccion,plataforma,tema,sentimiento},indicadores,version,ts}`, `{tipo:"pong",ts}`, `{tipo:"conexiones",total}`.
Cliente: `{tipo:"ping"}`, `{tipo:"snapshot"}`. Ignorar mensajes con version menor a la última recibida. 1008 = sesión terminada → ir a login y no reconectar.
indicadores: `{total,participantes,interacciones_por_participante,cobertura_padron,n_sentimiento,sentimiento_promedio|null,sentimiento:{negativo,neutro,positivo},por_tipo:[{etiqueta,total}],por_plataforma:[{etiqueta,total}],por_tema:[{etiqueta,total,n_sentimiento,sentimiento|null}],etiquetas:[{etiqueta,total}],heatmap:[{dia,hora,total}] (168),serie:[{fecha,total}],por_estatus:[{etiqueta,participantes,padron,tasa}],ultimas:[{id_interaccion,tipo_interaccion,plataforma,tema,sentimiento,fecha_hora}] (10),primera,ultima,zona:"UTC-6"}`

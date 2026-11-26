# Seguridad de la API en Go

Fuentes: OWASP API Security Top 10 2023, OWASP Cheat Sheets (Password Storage, Session Management, WebSocket, REST) y pkg.go.dev/net/http.

| Riesgo | Control | Dónde | Prueba |
|---|---|---|---|
| API1 objeto / API5 función | Toda ruta exige sesión. Escribir exige rol operador **y** Bearer; la cookie del navegador solo lee | api/servidor.go `con`, `escritura` | TestTodasLasRutasExigenSesion, TestPermisosDeEscritura |
| API2 autenticación | Argon2id (19 MiB, t=2, p=1), mensaje único, hash señuelo, token opaco de 256 bits guardado como SHA-256, 30 min de inactividad, tope 8 h (cookie) o 1 h (Bearer), logout en servidor | auth/auth.go | TestHash, TestExpiracion, TestCredenciales… |
| API3 propiedades | Entrada con campos permitidos; lo desconocido se rechaza. El feed no incluye texto, usuario ni ubicación | api/rutas.go `entradaInter` | TestValidacion |
| API4 consumo | Límites por IP, sesión, cuenta y conexión; cuerpo 16 KB; timeouts; Argon2 concurrente limitado; paginación ≤ 100 | api/servidor.go, cmd/api | TestLimiteDeLogin |
| API8 configuración | CSP, nosniff, DENY, no-store, sin CORS, Host y Origin en lista, HSTS con TLS. Sin TLS solo escucha en 127.0.0.1 | api/servidor.go | TestOrigenHostYCabeceras |
| CSRF / CSWSH | SameSite=Strict, http.CrossOriginProtection y Origin obligatorio en el handshake WS | api/ws.go | TestWebSocketReflejaAltaCambioYBaja |
| Inyección | Parámetros con nombre en SQL++; claves con expresión regular | capella/repo.go | TestValidacion |
| Concurrencia | ETag/If-Match y CAS | api/rutas.go `editar` | TestCRUDYConcurrencia |
| Privacidad | Se rechaza texto con lugares de quien no consintió; geo con k ≥ 5 | api/rutas.go `revisar` | TestValidacion, TestCambiarDeUsuario… |
| Dependencias | govulncheck y npm audit | — | sin vulnerabilidades conocidas al 24/11/2026 |

## Límites conocidos
- Sin TLS la cookie no lleva `Secure` ni `__Host-`: es solo para la demostración en la misma Mac. Con TLS_CERT y TLS_KEY se activan.
- Las sesiones viven en memoria: reiniciar la API obliga a entrar de nuevo, y cambiar el rol de una cuenta aplica al siguiente inicio de sesión.
- El filtro de lugares usa un catálogo: no reconoce lugares que no estén en los datos.
- La API usa la misma credencial de Capella que el ETL. Lo ideal es una aparte con menos permisos.

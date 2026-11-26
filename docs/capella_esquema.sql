-- Community 360 · Esquema en Couchbase Capella (ejecutar en Data Tools > Query, contexto: bucket community360)
-- 1) En la consola: crear bucket "community360" y scope "comunidad" (Data Tools > Buckets).
-- 2) Colecciones:
CREATE SCOPE `community360`.`comunidad` IF NOT EXISTS;
CREATE COLLECTION `community360`.`comunidad`.`usuarios` IF NOT EXISTS;
CREATE COLLECTION `community360`.`comunidad`.`interacciones` IF NOT EXISTS;
CREATE COLLECTION `community360`.`comunidad`.`cuarentena` IF NOT EXISTS;
CREATE COLLECTION `community360`.`comunidad`.`bitacora_etl` IF NOT EXISTS;
-- 3) Índices
CREATE PRIMARY INDEX IF NOT EXISTS ON `community360`.`comunidad`.`usuarios`;
CREATE PRIMARY INDEX IF NOT EXISTS ON `community360`.`comunidad`.`interacciones`;
CREATE PRIMARY INDEX IF NOT EXISTS ON `community360`.`comunidad`.`cuarentena`;
CREATE INDEX idx_usr_estatus IF NOT EXISTS ON `community360`.`comunidad`.`usuarios`(estatus, ultima_actividad);
CREATE INDEX idx_usr_consent IF NOT EXISTS ON `community360`.`comunidad`.`usuarios`(consentimiento_datos);
CREATE INDEX idx_int_usuario_fecha IF NOT EXISTS ON `community360`.`comunidad`.`interacciones`(id_usuario, fecha_hora);

-- 4) Consultas de verificación (evidencia de la Fase 2)
SELECT RAW COUNT(*) FROM `community360`.`comunidad`.`usuarios`;
SELECT RAW COUNT(*) FROM `community360`.`comunidad`.`usuarios` WHERE consentimiento_datos = false;
-- Debe devolver 0: ningún usuario sin consentimiento conserva ubicación
SELECT RAW COUNT(*) FROM `community360`.`comunidad`.`usuarios` WHERE consentimiento_datos = false AND ubicacion IS NOT MISSING;
-- Ejemplo de documento anonimizado
SELECT META(u).id, u.* FROM `community360`.`comunidad`.`usuarios` u USE KEYS "usuario::U000004";
-- Interacciones huérfanas (debe ser 0)
SELECT RAW COUNT(*) FROM `community360`.`comunidad`.`interacciones` i
WHERE NOT EXISTS (SELECT RAW 1 FROM `community360`.`comunidad`.`usuarios` u USE KEYS "usuario::" || i.id_usuario);
-- Cuarentena por motivo
SELECT q.origen, q.motivo, COUNT(*) AS total FROM `community360`.`comunidad`.`cuarentena` q GROUP BY q.origen, q.motivo;

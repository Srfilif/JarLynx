package migrations

import "embed"

// FS contiene los archivos SQL de migración de la raíz de este paquete.
// Se usa go:embed para que las migraciones viajen dentro del binario y
// puedan aplicarse automáticamente al arrancar la API (RUN_MIGRATIONS=true).
//
//go:embed *.sql
var FS embed.FS

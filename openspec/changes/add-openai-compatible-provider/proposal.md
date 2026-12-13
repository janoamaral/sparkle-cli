# Proposal

## Why

La configuración actual mezcla valores globales con detalles de Ollama y no
permite manejar varios proveedores y sus modelos de forma clara. Un catálogo
`providers` organiza la base, el modo, las credenciales y los modelos de cada
proveedor, permitiendo cambiar de backend y seleccionar modelos sin reescribir
la configuración.

## What Changes

- Reemplazar la configuración plana de proveedor por un mapa `providers`.
- Permitir que cada proveedor declare `base`, `mode`, `models` y opciones
  específicas como `api_key`.
- Soportar proveedores Ollama y OpenAI-compatible dentro del mismo catálogo.
- Usar `provider/model` para identificar inequívocamente el modelo activo,
  manteniendo nombres de modelo simples como compatibilidad.
- Mostrar cada modelo en el selector con el proveedor y el nombre del modelo,
  usando el proveedor en estilo secundario/gris.
- Mantener compatibilidad con `ollama_url`, `api_key` y `model` existentes
  cuando no se configure `providers`.
- Documentar una configuración mínima con Ollama y Strata.

## Capabilities

### New Capabilities

- `provider-modes`: Catálogo de proveedores, selección de protocolo, bases,
  modelos y configuración específica para operar mediante Ollama o endpoints
  compatibles con OpenAI.

### Modified Capabilities

<!-- No existing main capability requirements change. -->

## Impact

- `internal/config` para el catálogo de proveedores y compatibilidad de
  configuración.
- Cliente HTTP del proveedor para rutas, payloads y respuestas de ambos
  protocolos.
- Registro de proveedores, selección de modelos y enrutamiento de solicitudes.
- Integración de la TUI, búsqueda semántica y listado de modelos.
- Pruebas de chat, streaming, embeddings, modelos, selección y autenticación.
- Documentación y ejemplos; no se requieren dependencias nuevas.

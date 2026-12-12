# Tasks

## 1. Configuración y catálogo

- [x] 1.1 Agregar `ProviderConfig` y `providers` al modelo de configuración, incluyendo `base`, `mode`, `models`, `api_key` y etiqueta opcional; verificar carga, expansión de entorno y precedencia frente a valores planos.
- [x] 1.2 Validar identificadores, modos, bases y referencias `provider/model`; verificar errores para modo inválido, proveedor inexistente y modelo ambiguo.
- [x] 1.3 Implementar el fallback que sintetiza el proveedor Ollama desde `ollama_url`, `api_key` y `model`; verificar que configuraciones existentes mantengan el comportamiento actual.

## 2. Clientes y protocolos

- [x] 2.1 Extender el cliente HTTP para recibir la configuración de un proveedor y seleccionar rutas/payloads Ollama u OpenAI sin duplicar la integración de la TUI; verificar que las pruebas Ollama existentes sigan pasando.
- [x] 2.2 Implementar chat OpenAI con `POST /chat/completions`, `messages`, `model` y streaming SSE hasta `[DONE]`; verificar extracción de deltas con un servidor HTTP de prueba.
- [x] 2.3 Implementar embeddings OpenAI con `POST /embeddings` y listado con `GET /models`, transformando `data[].embedding` y `data[].id`; verificar respuestas de uno y varios vectores.
- [x] 2.4 Mantener autenticación Bearer y sanitización por proveedor, y hacer `PreloadModel` no-op en OpenAI; verificar que cada solicitud use solo la clave del proveedor seleccionado.

## 3. Selección e integración

- [x] 3.1 Crear un registro de proveedores que combine los modelos declarados o descubiertos y conserve `Provider` junto a `Name`; verificar carga de modelos de Ollama y Strata.
- [x] 3.2 Actualizar el selector para mostrar proveedor en estilo gris y modelo como texto principal, filtrar por ambos y devolver `provider/model`; verificar el renderizado y la selección con varios proveedores.
- [x] 3.3 Enrutar chat, precarga y búsqueda semántica mediante el proveedor del modelo activo; verificar pruebas de TUI, ejecución directa y embeddings.

## 4. Documentación y verificación

- [x] 4.1 Documentar la configuración `providers` con ejemplos de Ollama y Strata, modelo calificado y credenciales por entorno; verificar que los ejemplos coincidan con el esquema.
- [x] 4.2 Ejecutar `go test ./...` y corregir regresiones en configuración, ambos protocolos y selección de modelos; verificar que toda la suite finalice correctamente.

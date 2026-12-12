# Tasks

## 1. Configuración de la credencial

- [x] 1.1 Agregar `APIKey`/`api_key` al modelo y flujo de carga de `internal/config`, con valor vacío por defecto y expansión de variables de entorno; verificar con pruebas de configuración para valor directo, referencia resuelta y ausencia del campo.
- [x] 1.2 Confirmar que la validación de configuración acepta una clave opcional y no expone su contenido en errores; verificar ejecutando las pruebas de `internal/config`.

## 2. Autenticación del cliente HTTP

- [x] 2.1 Extender la creación del cliente Ollama para recibir la clave y centralizar la aplicación de `Authorization: Bearer <api_key>` en todas sus solicitudes; verificar con pruebas HTTP que chat, preload, embeddings y listado de modelos envían la cabecera cuando corresponde y no la envían vacía.
- [x] 2.2 Actualizar todos los puntos de construcción del cliente para pasar `cfg.APIKey`; verificar que el proyecto compile y que las pruebas existentes del paquete Ollama sigan pasando.
- [x] 2.3 Sanitizar mensajes de error derivados de respuestas HTTP para que no contengan la clave; verificar con una respuesta de prueba que incluya el secreto y una aserción de que el error devuelto no lo contiene.

## 3. Documentación y ejemplos

- [x] 3.1 Añadir `api_key` al archivo `examples/config/config.example.yaml` con una referencia de entorno segura y describir su uso en `USER_DOCS/02-configuration.md`; verificar que el ejemplo y el nombre de la opción coincidan con el modelo de configuración.
- [x] 3.2 Actualizar el README o la documentación del servidor para explicar el esquema Bearer, la interpolación de entorno y que la clave no debe registrarse; verificar que una búsqueda de `api_key` encuentre la configuración y la guía de uso.

## 4. Verificación integrada

- [x] 4.1 Ejecutar `go test ./...` y corregir cualquier regresión en carga de configuración, autenticación HTTP o integración de la TUI; verificar que toda la suite finalice correctamente.

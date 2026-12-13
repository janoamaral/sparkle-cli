# Design

## Context

El cliente HTTP actual está concentrado en `internal/ollama`, mientras que la
TUI mantiene un único `models.Provider` y un único modelo activo. La nueva
configuración necesita convertir ese flujo en un registro de proveedores sin
duplicar la integración de chat, búsqueda y selección.

## Goals / Non-Goals

**Goals:**

- Agrupar base, modo, credenciales y modelos bajo cada entrada de `providers`.
- Mantener compatibilidad con configuraciones planas existentes.
- Representar una selección como par proveedor-modelo y enrutarla al cliente
  adecuado.
- Mostrar el proveedor en estilo secundario y el modelo como texto principal.
- Mantener los protocolos Ollama y OpenAI compatibles.

**Non-Goals:**

- No añadir proveedores propietarios fuera de los modos soportados.
- No permitir que una clave global sobrescriba silenciosamente la clave del
  proveedor seleccionado.
- No implementar edición de proveedores desde la TUI.

## Decisions

1. **Mapa de configuración `providers`.** `Config` tendrá un mapa de
   identificador a `ProviderConfig`, con `Mode`, `Base`, `APIKey`, `Models` y
   un espacio de opciones específicas futuras. Los identificadores (`ollama`,
   `strata`) serán la identidad estable y la etiqueta visible se formará de
   manera legible a partir del identificador.

2. **Compatibilidad en la carga.** Si `providers` está vacío, se sintetizará
   una entrada `ollama` usando `ollama_url`, `api_key` y el modelo actual. Si
   existe `providers`, sus valores serán la fuente de verdad y no se mezclará
   una clave global con otros proveedores. Un `model` sin `/` se resolverá
   contra el proveedor heredado o el único proveedor configurado; un modelo
   `provider/model` será inequívoco.

3. **Catálogo de modelos.** Cada proveedor podrá declarar `models` como lista
   de identificadores. El registro expondrá modelos con `Provider` y `Name`.
   Si la lista está vacía, el cliente podrá consultar el endpoint de modelos
   del proveedor para conservar el descubrimiento actual.

4. **Registro y clientes.** La TUI construirá un cliente por proveedor y un
   registro que implemente la carga combinada. La selección conservará el
   proveedor junto al modelo; el cliente invocado se elegirá por proveedor,
   evitando cambiar temporalmente la configuración global.

5. **Presentación.** El modal renderizará una fila compuesta por etiqueta de
   proveedor con `textSubtle`/estilo gris y nombre de modelo con el estilo
   principal. El filtrado buscará en ambos campos y la selección devolverá el
   identificador calificado.

6. **Protocolos.** Cada cliente reutilizará la autenticación y sanitización
   actuales, pero resolverá sus rutas según `Mode`: Ollama conserva sus rutas;
   OpenAI usa `/chat/completions`, `/embeddings` y `/models` bajo `Base`.
   `PreloadModel` seguirá siendo no-op para OpenAI.

## Risks / Trade-offs

- [El mapa permite configuraciones ambiguas o duplicadas] → Validar
  identificadores, modos, bases y modelos calificados al cargar.
- [La compatibilidad plana puede ocultar errores de migración] → Solo activar
  el fallback cuando `providers` esté ausente y documentar la precedencia.
- [Muchos proveedores aumentan solicitudes al cargar modelos] → Priorizar
  listas declaradas y consultar endpoints solo cuando `models` esté vacío.
- [El proveedor visible puede no coincidir con la capitalización deseada] →
  Derivar una etiqueta legible del identificador y permitir un `label`
  opcional por proveedor.

## Migration Plan

Las configuraciones existentes continúan funcionando mediante el proveedor
Ollama sintetizado. Una configuración nueva puede ser:

```yaml
model: ollama/gemma4b
providers:
  ollama:
    mode: ollama
    base: http://localhost:11434
    models:
      - gemma4b
  strata:
    mode: openai
    base: https://strata.example/v1
    api_key: ${STRATA_API_KEY}
    models:
      - gpt-4o-mini
```

El rollback consiste en eliminar `providers` y volver a `ollama_url`, `api_key`
y `model` planos.

// An object with the key set to the value, or an empty one when the value
// is undefined, to spread into an object literal: the property is then
// left out rather than set to undefined, which is what an object whose
// optional properties can't hold undefined needs, as under TypeScript's
// exactOptionalPropertyTypes. Any other value, null, 0, "" and false
// included, is kept.
export function optional<K extends string, V>(key: K, value: V | undefined): { [P in K]?: V } {
  const property: { [P in K]?: V } = {};
  if (value !== undefined) {
    property[key] = value;
  }
  return property;
}

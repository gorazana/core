const fs = require('node:fs')
const path = require('node:path')
const wire = require('./build/ui/examples/generated/wire.js')
const original = JSON.parse(fs.readFileSync(path.join(__dirname, '../examples/generated/fixtures.json'), 'utf8'))
const decoders = {
  'access.authentication.login': wire.decodeAccessAuthenticationLoginResponse,
  'access.members.edit': wire.decodeAccessMembersEditResponse,
  'access.members.index': wire.decodeAccessMembersIndexResponse,
  'access.members.show': wire.decodeAccessMembersShowResponse,
  'documents.editor.index': wire.decodeDocumentsEditorIndexResponse,
}
const output = {}
for (const [id, fixture] of Object.entries(original)) {
  const decode = decoders[id]
  if (!decode) throw new Error('Missing concrete response decoder: ' + id)
  output[id] = { schema: JSON.parse(wire.encodePageSchema(wire.decodePageSchema(JSON.stringify(fixture.schema)))),
    response: decode(JSON.stringify(fixture.response)) }
  if (fixture.legacySchema) output[id].legacySchema = JSON.parse(wire.encodePageSchema(wire.decodePageSchema(JSON.stringify(fixture.legacySchema))))
}
const destination = path.join(__dirname, 'build/roundtrip.json')
fs.writeFileSync(destination, JSON.stringify(output))
console.log('Node decoded and re-encoded ' + Object.keys(output).length + ' concrete fixtures')

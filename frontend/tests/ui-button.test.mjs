import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { describe, it } from 'node:test'
import { compileScript, compileTemplate, parse } from '@vue/compiler-sfc'
describe('UiButton component', () => {
  it('compiles and includes loading and disabled states', async () => {
    const source = await readFile(new URL('../src/components/ui/UiButton.vue', import.meta.url), 'utf8')
    const { descriptor, errors } = parse(source, { filename: 'UiButton.vue' })
    assert.deepEqual(errors, [])
    assert.ok(descriptor.scriptSetup)
    assert.ok(descriptor.template)
    const script = compileScript(descriptor, { id: 'ui-button-test' })
    const template = compileTemplate({
      source: descriptor.template.content, filename: 'UiButton.vue', id: 'ui-button-test',
      compilerOptions: { bindingMetadata: script.bindings },
    })
    assert.deepEqual(template.errors, [])
    assert.match(template.code, /disabled/)
    assert.match(template.code, /aria-busy/)
    assert.match(template.code, /loading/)
  })
})

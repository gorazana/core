import fs from 'node:fs'
import path from 'node:path'
import assert from 'node:assert/strict'
import ts from 'typescript'

const issues=[]
for(const name of fs.readdirSync('src/plugins')){
  const file=path.join('src/plugins',name)
  const tree=ts.createSourceFile(file,fs.readFileSync(file,'utf8'),ts.ScriptTarget.Latest,true,ts.ScriptKind.TSX)
  function visit(node){
    if(ts.isImportDeclaration(node)&&!node.moduleSpecifier.text.startsWith('../kit/'))issues.push(`${file}: non-kit import`)
    if(ts.isJsxAttribute(node)&&['className','style','dangerouslySetInnerHTML'].includes(node.name.text))issues.push(`${file}: styling or raw HTML escape`)
    if((ts.isJsxOpeningElement(node)||ts.isJsxSelfClosingElement(node))&&/^[a-z]/.test(node.tagName.getText(tree)))issues.push(`${file}: raw DOM instead of kit part`)
    if(ts.isIdentifier(node)&&['document','window','eval','Function'].includes(node.text))issues.push(`${file}: unmanaged runtime surface`)
    ts.forEachChild(node,visit)
  }
  visit(tree)
}
function walk(dir){for(const item of fs.readdirSync(dir,{withFileTypes:true})){const file=path.join(dir,item.name);if(item.isDirectory())walk(file);else if(file.endsWith('.css')&&!file.startsWith('src/kit/')&&!file.startsWith('src/generated/'))issues.push(`${file}: stylesheet outside kit`)} }
walk('src')
assert.deepEqual(issues,[])
console.log('PASS proof plugin imports, markup and styles remain inside kit boundary.')

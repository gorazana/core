// N25: shared presentation primitives are implemented in core, consumed by
// pages and modules. These rules are deliberately independent of module names.
const rule = (messages, create) => ({ meta: { type: 'problem', schema: [], messages }, create })
const attr = (node, key) => node.attributes.find(a => a.type === 'JSXAttribute' && a.name.name === key)
const tag = node => node.name.type === 'JSXIdentifier' ? node.name.name : ''
function literals(node) {
  if (!node) return []
  if (node.type === 'Literal') return typeof node.value === 'string' ? [node.value] : []
  if (node.type === 'JSXExpressionContainer') return literals(node.expression)
  if (node.type === 'TemplateLiteral') return [...node.quasis.map(q => q.value.cooked || ''), ...node.expressions.flatMap(literals)]
  if (node.type === 'ConditionalExpression') return [...literals(node.consequent), ...literals(node.alternate)]
  if (node.type === 'LogicalExpression' || node.type === 'BinaryExpression') return [...literals(node.left), ...literals(node.right)]
  if (node.type === 'ArrayExpression') return node.elements.flatMap(literals)
  if (node.type === 'CallExpression' && node.callee.type === 'Identifier' && /^(?:clsx|classnames|cn)$/.test(node.callee.name)) return node.arguments.flatMap(literals)
  return []
}
const classes = node => literals(attr(node, 'className')?.value).join(' ').split(/\s+/).filter(Boolean)
const values = (node, key) => literals(attr(node,key)?.value)

// Only semantic markup / component shells are checked, not ordinary section
// headings, lists in prose, hidden transport inputs, or SVG drawing geometry.
const shellPatterns = [
  ['PageHeader', /(?:^|-)data-head(?:$|-)|(?:^|-)page-header(?:$|-)|(?:^|-)page-head(?:$|-)/],
  ['DataTable / shared list', /(?:^|-)(?:record-list|result-list|data-list|item-list)(?:$|-)/],
  ['DataToolbar', /(?:^|-)toolbar(?:$|-)(?!button|icon|action|group|divider|label)/],
  ['Pagination', /(?:^|-)pager(?:$|-)|(?:^|-)pagination(?:$|-)/],
  ['Callout', /(?:^|-)(?:callout|alert|notice|form-feedback)(?:$|-)/],
  ['Drawer / Modal / ConfirmDialog', /(?:^|-)(?:drawer|modal|dialog)(?:$|-)(?!body|footer|content|actions|title|heading|form)/],
  ['EmptyState', /(?:^|-)(?:empty-state|panel-empty|empty)(?:$|-)/],
  ['shared card / panel', /(?:^|-)(?:card|panel)(?:$|-)(?!body|footer|content|actions|title|heading|head|header|grid|row|list|group|empty|form|label|value|link|icon|meta|description|text)/],
]
export const n25Rules = {
  'shared-table': rule({ raw: 'N25: use DataTable (plain for a compact sub-list), not a raw <table>.' }, context => ({
    JSXOpeningElement(node) { if (tag(node) === 'table') context.report({ node, messageId: 'raw' }) },
  })),
  'shared-field': rule({ raw: 'N25: use {{component}} for this native form control.' }, context => ({
    JSXOpeningElement(node) {
      const name = tag(node)
      if (!['input','select','textarea','button'].includes(name)) return
      const type = values(node,'type')[0]
      if (name === 'input' && type === 'hidden') return
      const component = name === 'button' ? 'Button' : name === 'select' ? 'Select / SearchPicker' : name === 'textarea' ? 'Textarea' :
        type === 'file' ? 'FileInput' : ['date','time','datetime-local'].includes(type) ? 'DateTimeField' :
        ['checkbox','radio'].includes(type) ? 'Checkbox / shared choice control' : type === 'search' ? 'SearchField' : 'Field'
      context.report({ node, messageId:'raw', data:{component} })
    },
  })),
  'shared-page-structure': rule({ shell: 'N25: use {{component}} rather than a local {{element}} structure.' }, context => ({
    JSXOpeningElement(node) {
      const element = tag(node)
      if (!/^[a-z]/.test(element)) return
      const css = classes(node)
      const roles = values(node,'role')
      let component = element === 'h1' ? 'PageHeader' : element === 'dl' ? 'DescriptionList' :
        element === 'dialog' || roles.some(r => ['dialog','alertdialog'].includes(r)) ? 'Drawer / Modal / ConfirmDialog' :
        roles.includes('alert') ? 'Callout' : roles.includes('toolbar') ? 'DataToolbar' : roles.includes('listbox') ? 'SearchPicker' : undefined
      if (!component && ['div','section','article','aside','header','nav','p','form','fieldset','ul','ol'].includes(element)) {
        component = shellPatterns.find(([,pattern]) => css.some(c => c.startsWith('ui-') && pattern.test(c)))?.[0]
      }
      // A repeated JSX list is a record/list presentation candidate. Static
      // editorial lists are not treated as data tables.
      if (!component && ['ul','ol'].includes(element) && node.parent?.type==='JSXElement') {
        const repeated=node.parent.children.some(child=>child.type==='JSXExpressionContainer' && /\.map\s*\(/.test(context.sourceCode.getText(child.expression)))
        if(repeated) component='DataTable / shared list'
      }
      if (component) context.report({ node, messageId:'shell', data:{component,element} })
    },
  })),
  'shared-layout': rule({ raw: 'N25: use WorkspaceLayout / PublicLayout rather than a local page shell or passthrough layout.' }, context => ({
    JSXOpeningElement(node) { if(tag(node)==='main') context.report({node,messageId:'raw'}) },
    AssignmentExpression(node) {
      if(node.left.type!=='MemberExpression'||node.left.computed||node.left.property.name!=='layout') return
      const fn=node.right
      if(!['ArrowFunctionExpression','FunctionExpression'].includes(fn.type)||fn.params.length!==1||fn.params[0].type!=='Identifier') return
      const body=fn.body
      const returned=body.type==='BlockStatement'&&body.body.length===1&&body.body[0].type==='ReturnStatement'?body.body[0].argument:body
      if(returned?.type==='Identifier'&&returned.name===fn.params[0].name) context.report({node,messageId:'raw'})
    },
  })),
  'no-inline-style': rule({ raw: 'N25: use shared token-driven styles, not an inline style attribute.' }, context => ({
    JSXAttribute(node) { if (node.name.name === 'style') context.report({ node, messageId:'raw' }) },
  })),
}
export const n25Severity = Object.fromEntries(Object.keys(n25Rules).map(key => ['starter/'+key, 'error']))

export function n25Suppression(comment) {
  const value=comment.value.trim()
  const disabled=value.match(/^eslint-disable(?:-next-line|-line)?(?:\s+([\s\S]*))?$/)
  if(disabled) {
    const names=(disabled[1]||'').split(/(?:^|\s)--(?:\s|$)/,1)[0].trim()
    return !names || names==='--' || Object.keys(n25Rules).some(key=>names.includes('starter/'+key))
  }
  return /^eslint\s/.test(value)&&Object.keys(n25Rules).some(key=>value.includes('starter/'+key))
}

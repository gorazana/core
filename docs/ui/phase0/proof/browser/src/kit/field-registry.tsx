import type { ComponentType } from 'react'

export type FieldProps = {id:string;value:string;onChange:(value:string)=>void;options:{currency:'USD'|'EUR'}}
export type KitFieldPlugin = {id:string;version:1;parts:readonly string[];render:ComponentType<FieldProps>}
const fields=new Map<string,KitFieldPlugin>()
const kitParts=new Set(['Field','TextInput','Unit'])

// Minimal registration spike. Production generation/Go parity is a later gate.
export function registerFieldPlugin(plugin:KitFieldPlugin) {
  const key=`${plugin.id}@${plugin.version}`
  if(fields.has(key))throw new Error(`Duplicate kit field plugin ${key}`)
  if(plugin.parts.some(part=>!kitParts.has(part)))throw new Error('Plugin requested an unregistered kit part')
  fields.set(key,plugin)
}
export function PluginField({type,...props}:FieldProps&{type:{id:string;version:number}}) {
  const plugin=fields.get(`${type.id}@${type.version}`)
  if(!plugin)throw new Error(`Unregistered kit field ${type.id}@${type.version}`)
  if(props.options.currency!=='USD'&&props.options.currency!=='EUR')throw new Error('Invalid amount plugin options')
  const Renderer=plugin.render
  return <Renderer {...props}/>
}

export type Row = { id: number; name?: string; status?: string; email?: string }
export type Data = { rows: Row[]; cursor: number; nextCursor: number; hasMore: boolean; pageSize: number; total: number; columns: string[]; status: string }
export type TypeRef = { id: string; version: number }
export type ColumnOptions = {text?: object;status?:{states:Array<{value:string;label:{key:string};meaning:'success'|'warning'|'neutral'}>}}
export type Column = { id: string; type: TypeRef; value: {model: string; property: string}; label: {key: string}; options: ColumnOptions }
export type Definition = { ref: {id: string; version: number}; page: { list: {columns: Column[]} } }
export type DataResponse = {schemaRef:{id:string;version:number};data:{rows:Row[];pagination:{mode:'cursor';limit:number;nextCursor?:string;total?:number};query:{cursor:number;columns:string[];status:string}};controls:{revision:string;page:unknown[];bulk:unknown[];fields:unknown[];records:unknown[]};fieldErrors:unknown[]}
export type Props = { data: DataResponse; definition?: Definition; definitionETag: string }
export function toViewState(response:DataResponse):Data {const {rows,pagination,query}=response.data;return {rows,cursor:query.cursor,nextCursor:Number(pagination.nextCursor??query.cursor),hasMore:pagination.nextCursor!==undefined,pageSize:pagination.limit,total:pagination.total??0,columns:query.columns,status:query.status}}

declare global {
  interface Window {
    uiProofReady?: number
    uiProofErrors: string[]
    uiProofCSP: Array<{directive: string; blockedURI: string}>
    uiProofDefinitionCache: Map<string, Definition>
    uiProofRevisit: () => void
  }
}

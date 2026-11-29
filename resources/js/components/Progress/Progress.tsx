/** Native progress semantics with a shared token-driven track and fill. */
export function Progress({value,labelledby}:{value:number;labelledby:string}) {
  return <progress className="ui-progress" aria-labelledby={labelledby} max={100} value={Math.max(0,Math.min(100,value))}/>
}

import assert from 'node:assert/strict';
export class OwnedResources {
  #entries=new Map();#completion=null;
  own(id,close){assert(!this.#completion,'Owner already closing');assert(!this.#entries.has(id),'Duplicate owner');this.#entries.set(id,{close,joined:false});return id;}
  close(){
    if(this.#completion)return this.#completion;
    this.#completion=(async()=>{const failures=[];for(const [id,entry] of [...this.#entries].reverse()){try{await entry.close();entry.joined=true;}catch(error){failures.push(new Error(id,{cause:error}));}}if(failures.length)throw new AggregateError(failures,'Owned resource close/join failure');assert([...this.#entries.values()].every(item=>item.joined));})();return this.#completion;
  }
  get state(){return [...this.#entries].map(([id,item])=>({id,joined:item.joined}));}
}

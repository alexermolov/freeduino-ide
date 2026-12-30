export namespace main {
	
	export class BuildRequest {
	    sketch: string;
	    fqbn: string;
	    port?: string;
	    programmer?: string;
	    verbose: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BuildRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sketch = source["sketch"];
	        this.fqbn = source["fqbn"];
	        this.port = source["port"];
	        this.programmer = source["programmer"];
	        this.verbose = source["verbose"];
	    }
	}
	export class BuildResult {
	    success: boolean;
	    output: string;
	
	    static createFrom(source: any = {}) {
	        return new BuildResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.output = source["output"];
	    }
	}
	export class DebugInfo {
	    supported: boolean;
	    message: string;
	    boards: string[];
	
	    static createFrom(source: any = {}) {
	        return new DebugInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.supported = source["supported"];
	        this.message = source["message"];
	        this.boards = source["boards"];
	    }
	}
	export class SerialState {
	    open: boolean;
	    port?: string;
	    baud?: number;
	
	    static createFrom(source: any = {}) {
	        return new SerialState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.open = source["open"];
	        this.port = source["port"];
	        this.baud = source["baud"];
	    }
	}
	export class SetupStatus {
	    ready: boolean;
	    binaryPath: string;
	    baseDir: string;
	    workspaceDir: string;
	    platform: string;
	    version?: string;
	
	    static createFrom(source: any = {}) {
	        return new SetupStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ready = source["ready"];
	        this.binaryPath = source["binaryPath"];
	        this.baseDir = source["baseDir"];
	        this.workspaceDir = source["workspaceDir"];
	        this.platform = source["platform"];
	        this.version = source["version"];
	    }
	}
	export class SketchFile {
	    name: string;
	    path: string;
	    ext: string;
	    isDir: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SketchFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.ext = source["ext"];
	        this.isDir = source["isDir"];
	    }
	}
	export class Sketch {
	    name: string;
	    path: string;
	    files: SketchFile[];
	
	    static createFrom(source: any = {}) {
	        return new Sketch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.files = this.convertValues(source["files"], SketchFile);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace toolchain {
	
	export class Board {
	    name: string;
	    fqbn: string;
	
	    static createFrom(source: any = {}) {
	        return new Board(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.fqbn = source["fqbn"];
	    }
	}
	export class CompletionSymbol {
	    label: string;
	    kind: string;
	    detail?: string;
	    params?: string[];
	    file?: string;
	    line?: number;
	
	    static createFrom(source: any = {}) {
	        return new CompletionSymbol(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.kind = source["kind"];
	        this.detail = source["detail"];
	        this.params = source["params"];
	        this.file = source["file"];
	        this.line = source["line"];
	    }
	}
	    export class CompletionIndex {
	    symbols: CompletionSymbol[];
	    members: Record<string, Array<CompletionSymbol>>;
	    instances: Record<string, string>;
	    headers: string[];
	
	    static createFrom(source: any = {}) {
	        return new CompletionIndex(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.symbols = this.convertValues(source["symbols"], CompletionSymbol);
	        this.members = this.convertValues(source["members"], Array<CompletionSymbol>, true);
	        this.instances = source["instances"];
	        this.headers = source["headers"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Core {
	    id: string;
	    name: string;
	    author?: string;
	    installedVersion?: string;
	    latestVersion?: string;
	    installed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Core(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.author = source["author"];
	        this.installedVersion = source["installedVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.installed = source["installed"];
	    }
	}
	export class Library {
	    name: string;
	    version?: string;
	    author?: string;
	    sentence?: string;
	    installedVersion?: string;
	    latestVersion?: string;
	    installed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Library(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.author = source["author"];
	        this.sentence = source["sentence"];
	        this.installedVersion = source["installedVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.installed = source["installed"];
	    }
	}
	export class Port {
	    address: string;
	    label: string;
	    protocol: string;
	    boards?: Board[];
	
	    static createFrom(source: any = {}) {
	        return new Port(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.address = source["address"];
	        this.label = source["label"];
	        this.protocol = source["protocol"];
	        this.boards = this.convertValues(source["boards"], Board);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Programmer {
	    id: string;
	    name: string;
	    platform?: string;
	
	    static createFrom(source: any = {}) {
	        return new Programmer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.platform = source["platform"];
	    }
	}

}


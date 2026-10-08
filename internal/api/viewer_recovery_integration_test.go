package api

import (
	"context"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"global-browser/internal/worker"
)

func TestViewerRecoveryDoesNotDiscardValidSession(t *testing.T) {
	if os.Getenv("GLOBAL_BROWSER_INTEGRATION") != "1" {
		t.Skip("opt-in browser JavaScript lifecycle regression")
	}
	server := httptest.NewServer(testHandler(t))
	defer server.Close()
	path, err := worker.ResolveChromium(os.Getenv("BROWSER_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts, chromedp.ExecPath(path))
	alloc, stop := chromedp.NewExecAllocator(context.Background(), opts...)
	defer stop()
	root, closeBrowser := chromedp.NewContext(alloc)
	defer closeBrowser()
	ctx, cancel := context.WithTimeout(root, time.Minute)
	defer cancel()
	var passed bool
	err = chromedp.Run(ctx, chromedp.Navigate(server.URL), chromedp.Evaluate(`(async()=>{
      const {Viewer}=await import('/viewer.js');
      const native=window.WebSocket;
      window.WebSocket=class {static OPEN=1; constructor(){this.readyState=1;} send(){} close(){this.readyState=3;}};
      const session={id:'fixture-session', access_token:'fixture-token', unlimited:true, width:1280,height:800,url:'https://example.com',region:'US',mode:'local'};
      let ended=0;
      const viewer=new Viewer(async()=>session,()=>ended++);
      const expect=(ok,message)=>{if(!ok)throw new Error(message);};
      try {
        viewer.start(session);
        for(let i=0;i<9;i++){
          viewer.connect(); viewer.socket.onclose({code:1006});
          await Promise.resolve(); await Promise.resolve();
          clearTimeout(viewer.reconnectTimer);
        }
        expect(viewer.session===session && !viewer.stopped && ended===0,'valid session discarded after retry limit');
        viewer.request=async()=>{throw new TypeError('offline');};
        await viewer.reconnect(session); clearTimeout(viewer.reconnectTimer);
        expect(viewer.session===session && ended===0,'offline check discarded session');
        viewer.socket.onclose({code:1008,reason:'this session already has a connected controller'});
        await Promise.resolve(); await Promise.resolve(); clearTimeout(viewer.reconnectTimer);
        expect(viewer.session===session,'refresh lease conflict ended browser');
        document.querySelector('#browser-title').textContent='Previous website';
        viewer.request=async()=>{throw Object.assign(new Error('gone'),{status:404});};
        await viewer.reconnect(session);
        expect(!viewer.session && ended===1 && viewer.root.hidden && viewer.fields.disabled,'closed session did not clear viewer');
        expect(document.querySelector('#browser-title').textContent==='Your browser' && viewer.address.value==='' && !sessionStorage.getItem('global-browser-session'),'stale title or token retained');
        viewer.finish('duplicate'); expect(ended===1,'duplicate end callback');
        sessionStorage.setItem('global-browser-session',JSON.stringify(session));
        viewer.request=async()=>{throw new TypeError('offline');};
        await viewer.restore();
        expect(viewer.session?.id===session.id && !viewer.ready,'offline refresh lost token or enabled unauthenticated controls');
        for(const status of [401,403]){
          viewer.request=async()=>{throw Object.assign(new Error('denied'),{status});};
          await viewer.reconnect(viewer.session);
          expect(!viewer.session && viewer.root.hidden,'authentication rejection did not end viewer');
          if(status===401)viewer.start(session);
        }
        viewer.start(session);
        let complete;
        viewer.request=()=>new Promise(resolve=>complete=resolve);
        const pending=viewer.reconnect(session);
        viewer.finish('ended while check pending');
        complete(session); await pending;
        expect(!viewer.session && viewer.stopped,'late reconnect resurrected ended session');
        return true;
      } finally {viewer.finish('test cleanup'); window.WebSocket=native;}
    })()`, &passed, func(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) }))
	if err != nil || !passed {
		t.Fatal("viewer recovery lifecycle", err)
	}
}

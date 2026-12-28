// Stand-ins for Windows features that Wine lacks, built against the real headers
// so every structure LookyLook reads or fills has its true layout.
#define _WIN32_WINNT 0x0A00
#include <winsock2.h>
#include <windows.h>
#include <wmistr.h>
#include <evntrace.h>
#include <evntcons.h>
#include <pdh.h>
#include <pdhmsg.h>
#include <winevt.h>
#include <wlanapi.h>
#include <cfgmgr32.h>
#include <tlhelp32.h>
#include <stdio.h>
#include <string.h>
typedef struct{BOOLEAN FilterIn;UCHAR Reserved;USHORT Count;USHORT Events[1];}EFID;
#define X __declspec(dllexport)
static FILE*lg(){static FILE*f;if(!f)f=fopen("C:\\standin\\log.txt","w");return f;}
#define L(...) do{fprintf(lg(),__VA_ARGS__);fflush(lg());}while(0)
static volatile LONG stopped[8];

X ULONG WINAPI f_StartTraceW(PTRACEHANDLE h,LPCWSTR n,PEVENT_TRACE_PROPERTIES p){
  *h=(p->LogFileMode&0x02000000)?1:2; stopped[*h]=0;
  L("StartTrace %ls size=%lu mode=%lx flags=%lx clock=%lu wnode=%lx buf=%lu nameoff=%lu\n",n,p->Wnode.BufferSize,p->LogFileMode,p->EnableFlags,p->Wnode.ClientContext,p->Wnode.Flags,p->BufferSize,p->LoggerNameOffset);
  if(p->Wnode.BufferSize<sizeof(*p)+2*(wcslen(n)+1)||p->LoggerNameOffset!=sizeof(*p)) return ERROR_BAD_LENGTH;
  return 0;}
X ULONG WINAPI f_ControlTraceW(TRACEHANDLE h,LPCWSTR n,PEVENT_TRACE_PROPERTIES p,ULONG c){ static int fl; if(c==3){if(!fl++)L("Flush %llu size=%lu\n",h,p->Wnode.BufferSize);} else L("Control %llu code=%lu\n",h,c); if(c==1&&h<8)stopped[h]=1; return 0;}
X ULONG WINAPI f_EnableTraceEx2(TRACEHANDLE h,LPCGUID g,ULONG code,UCHAR lvl,ULONGLONG any,ULONGLONG all,ULONG to,PENABLE_TRACE_PARAMETERS p){
  L("Enable %llu %08lx code=%lu lvl=%u any=%llx",h,g->Data1,code,lvl,any);
  if(p){EFID*f=(void*)(ULONG_PTR)p->EnableFilterDesc->Ptr;
    if(p->Version!=2||p->FilterDescCount!=1||p->EnableFilterDesc->Type!=0x80000200||p->EnableFilterDesc->Size!=4+2*f->Count||!f->FilterIn){L(" BAD FILTER\n");return ERROR_INVALID_PARAMETER;}
    L(" ids=%u first=%u",f->Count,f->Events[0]);}
  L("\n"); return 0;}
static EVENT_TRACE_LOGFILEW lf[4];
X TRACEHANDLE WINAPI f_OpenTraceW(PEVENT_TRACE_LOGFILEW l){ int k=wcsstr(l->LoggerName,L"kernel")?1:2; lf[k]=*l; L("Open %ls mode=%lx cb=%p\n",l->LoggerName,l->ProcessTraceMode,l->EventRecordCallback); return k;}
X ULONG WINAPI f_CloseTrace(TRACEHANDLE h){return 0;}
static LONGLONG now(){LARGE_INTEGER q;QueryPerformanceCounter(&q);return q.QuadPart;}
static LONGLONG freq(){LARGE_INTEGER q;QueryPerformanceFrequency(&q);return q.QuadPart;}
static void emit(int k,const GUID*g,int id,int op,int ver,DWORD pid,DWORD tid,LONGLONG ts,void*d,int n){
  EVENT_RECORD r; memset(&r,0,sizeof r); r.EventHeader.ProviderId=*g; r.EventHeader.EventDescriptor.Id=id; r.EventHeader.EventDescriptor.Opcode=op; r.EventHeader.EventDescriptor.Version=ver;
  r.EventHeader.ProcessId=pid; r.EventHeader.ThreadId=tid; r.EventHeader.TimeStamp.QuadPart=ts; r.UserData=d; r.UserDataLength=n; lf[k].EventRecordCallback(&r);}
static const GUID Disk={0x3d6fa8d4,0xfe05,0x11d0,{0x9d,0xda,0,0xc0,0x4f,0xd7,0xba,0x7c}},Proc={0x3d6fa8d0,0xfe05,0x11d0,{0x9d,0xda,0,0xc0,0x4f,0xd7,0xba,0x7c}},
 Tcp={0x9a280ac0,0xc8e0,0x11d1,{0x84,0xe2,0,0xc0,0x4f,0xb9,0x98,0xa2}},Perf={0xce1dbfb4,0x137e,0x4da6,{0x87,0xb0,0x3f,0x59,0xaa,0x10,0x2c,0xbc}},
 Dxgi={0xca11c036,0x0102,0x4a2d,{0xa6,0xad,0xf0,0x3c,0xfe,0xd5,0xd3,0xc9}},Dns={0x1c95126e,0x7eea,0x49a9,{0xa3,0xfe,0xa3,0x78,0xb0,0x3d,0xdb,0x4d}};
static DWORD fg(){DWORD p=0;GetWindowThreadProcessId(GetForegroundWindow(),&p);return p;}
static DWORD other(DWORD*tid){ // some process that is not in front
  DWORD f=fg(),self=GetCurrentProcessId(),r=0; HANDLE s=CreateToolhelp32Snapshot(TH32CS_SNAPTHREAD,0); THREADENTRY32 t={sizeof t};
  if(Thread32First(s,&t))do{ if(t.th32OwnerProcessID!=f&&t.th32OwnerProcessID!=self&&t.th32OwnerProcessID>4){r=t.th32OwnerProcessID;*tid=t.th32ThreadID;break;} }while(Thread32Next(s,&t)); CloseHandle(s); return r;}
#pragma pack(push,1)
struct net4{DWORD pid,size,d,s;USHORT dp,sp;DWORD a,b,c;ULONGLONG id;};
struct dio{DWORD disk,flags,size,res;ULONGLONG off,file,irp;ULONGLONG resp;DWORD tid;};
struct dpc{ULONGLONG t,fn;};
#pragma pack(pop)
X ULONG WINAPI f_ProcessTrace(PTRACEHANDLE h,ULONG n,LPFILETIME a,LPFILETIME b){
  int k=(int)*h; LONGLONG F=freq(),t0=now(); int hit=0,proc=0,flood=GetFileAttributesW(L"C:\\standin\\flood")!=INVALID_FILE_ATTRIBUTES; DWORD tid=0,op=0;
  if(k==2){ BYTE d[256]; wchar_t*w=(wchar_t*)d; memset(d,0,256); wcscpy(w,L"play.example.net"); BYTE*p=d+2*(wcslen(w)+1)+16; wcscpy((wchar_t*)p,L"203.0.113.9;"); emit(2,&Dns,3008,0,0,fg(),1,now(),d,(int)(p-d)+26); }
  for(LONGLONG i=0;!stopped[k];i++){ double el=(double)(now()-t0)/F;
    if(k==2){ // a game at about 140 fps with one 180 ms hitch every 20 s
      struct{ULONGLONG sc;DWORD fl;INT iv;}p={0x1234,0,0};
      int phase=(int)el%20; if(el>14&&phase==14&&hit!=(int)el/20+1){hit=(int)el/20+1;Sleep(180);}
      emit(2,&Dxgi,42,1,0,fg(),1,now(),&p,16); Sleep(7);
    } else {
      if(!(i%50))op=other(&tid);
      struct net4 m={fg(),1400,0x097100cb,0x0201a8c0,0xbb01,0x01c0}; emit(1,&Tcp,0,11,2,-1,-1,now(),&m,sizeof m); m.size=90; emit(1,&Tcp,0,10,2,-1,-1,now(),&m,40);
      int phase=(int)el%20, bad=el>14&&phase==14;
      struct dio q={0,0,bad?1048576:4096,0,0,1,2,(ULONGLONG)(F*(bad?0.160:0.0004)),tid}; emit(1,&Disk,0,10,3,-1,-1,now(),&q,sizeof q);
      struct dpc z={now()-(LONGLONG)(F*0.0003),0xfffff80000001000ull}; emit(1,&Perf,0,68,2,-1,-1,now(),&z,16);
      if(el>5&&!proc){proc=1; BYTE d[1024];memset(d,0,sizeof d);*(DWORD*)(d+8)=99996;*(DWORD*)(d+12)=op; int o=36;*(ULONGLONG*)(d+o)=0xffff800012345678ull;d[o+16]=1;d[o+17]=5;o+=16+8+20;
        strcpy((char*)d+o,"powershell.exe");o+=15; wchar_t*c=(wchar_t*)(d+o); wcscpy(c,L"powershell.exe -w hidden -enc SQBFAFgAIAAoAE4AZQB3AC0ATwBiAGoAZQBjAHQAIABOAGUAdAAuAFcAZQBiAA=="); o+=2*(int)(wcslen(c)+1); emit(1,&Proc,0,1,4,op,1,now(),d,o+8);}
      if(flood){for(int j=0;j<1000;j++){struct dpc y={now()-(LONGLONG)(F*0.0001),0xfffff80000001000ull+j%40*64};emit(1,&Perf,0,j%2?68:67,2,-1,-1,now(),&y,16);if(j%10==0)emit(1,&Tcp,0,11,2,-1,-1,now(),&m,sizeof m);}}
      Sleep(20);
    } }
  L("ProcessTrace %d ends\n",k); return 0;}

// ---- event log ----
static const wchar_t*xml[]={
L"<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='nvlddmkm'/><EventID Qualifiers='49322'>153</EventID><Version>0</Version><Level>2</Level><TimeCreated SystemTime='%s'/><EventRecordID>%d</EventRecordID><Channel>System</Channel></System><EventData><Data>\\Device\\Video3</Data><Data>Error occurred on GPUID: 100</Data></EventData></Event>",
L"<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Microsoft-Windows-DistributedCOM' Guid='{1B562E86-B7AA-4131-BADC-B6F3A001407E}' EventSourceName='DCOM'/><EventID Qualifiers='0'>10016</EventID><Level>3</Level><TimeCreated SystemTime='%s'/><EventRecordID>%d</EventRecordID></System><EventData><Data Name='param1'>application-specific</Data></EventData></Event>",
L"<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Service Control Manager' Guid='{555908d1-a6d7-4695-8e1e-26931d2012f4}' EventSourceName='Service Control Manager'/><EventID Qualifiers='16384'>7045</EventID><Level>4</Level><TimeCreated SystemTime='%s'/><EventRecordID>%d</EventRecordID></System><EventData><Data Name='ServiceName'>Test &amp; Service</Data><Data Name='ImagePath'>C:\\Users\\me\\AppData\\Local\\Temp\\x.exe</Data></EventData></Event>"};
typedef struct{int kind,i,n;wchar_t ch[80];}H; static int rec=100;
X EVT_HANDLE WINAPI f_EvtQuery(EVT_HANDLE s,LPCWSTR p,LPCWSTR q,DWORD f){ L("EvtQuery %ls %ls\n",p,q); if(wcscmp(p,L"System")){if(!wcscmp(p,L"Security")){SetLastError(5);return 0;}} H*h=calloc(1,sizeof*h);wcscpy(h->ch,p);h->n=wcscmp(p,L"System")?0:(wcsstr(q,L"timediff")?3:0);return h;}
X BOOL WINAPI f_EvtNext(EVT_HANDLE r,DWORD n,EVT_HANDLE*e,DWORD t,DWORD f,PDWORD got){H*h=r;*got=0;while(h->i<h->n&&*got<n){H*x=calloc(1,sizeof*x);x->kind=h->i++;e[(*got)++]=x;} if(!*got){SetLastError(259);return 0;} return 1;}
X BOOL WINAPI f_EvtRender(EVT_HANDLE c,EVT_HANDLE e,DWORD fl,DWORD sz,PVOID b,PDWORD used,PDWORD pc){H*h=e;SYSTEMTIME s;GetSystemTime(&s);wchar_t t[64];swprintf(t,64,L"%04d-%02d-%02dT%02d:%02d:%02d.1234567Z",s.wYear,s.wMonth,s.wDay,s.wHour,s.wMinute,s.wSecond);
  static wchar_t o[4096];swprintf(o,4096,xml[h->kind],t,rec++);*used=(DWORD)(2*(wcslen(o)+1));*pc=0;if(sz<*used)return 0;memcpy(b,o,*used);return 1;}
X BOOL WINAPI f_EvtClose(EVT_HANDLE h){free(h);return 1;}
X EVT_HANDLE WINAPI f_EvtOpenPublisherMetadata(EVT_HANDLE s,LPCWSTR p,LPCWSTR l,LCID c,DWORD f){return wcsstr(p,L"Service")?(EVT_HANDLE)calloc(1,sizeof(H)):0;}
X BOOL WINAPI f_EvtFormatMessage(EVT_HANDLE p,EVT_HANDLE e,DWORD m,DWORD vc,PEVT_VARIANT v,DWORD fl,DWORD sz,LPWSTR b,PDWORD used){wcscpy(b,L"A service was installed in the system.\r\n");*used=(DWORD)wcslen(b)+1;return fl==EvtFormatMessageEvent;}

// ---- counters ----
static wchar_t paths[16][80];static int np;
X PDH_STATUS WINAPI f_PdhOpenQueryW(LPCWSTR s,DWORD_PTR u,PDH_HQUERY*q){*q=(PDH_HQUERY)1;return 0;}
X PDH_STATUS WINAPI f_PdhAddEnglishCounterW(PDH_HQUERY q,LPCWSTR p,DWORD_PTR u,PDH_HCOUNTER*c){wcscpy(paths[np],p);*c=(PDH_HCOUNTER)(ULONG_PTR)(++np);L("Pdh %ls\n",p);return 0;}
X PDH_STATUS WINAPI f_PdhCollectQueryData(PDH_HQUERY q){return 0;}
X PDH_STATUS WINAPI f_PdhGetFormattedCounterArrayW(PDH_HCOUNTER c,DWORD f,LPDWORD sz,LPDWORD n,PPDH_FMT_COUNTERVALUE_ITEM_W it){
  wchar_t*p=paths[(ULONG_PTR)c-1],nm[4][100];double v[4];int k=0; if(f!=(PDH_FMT_DOUBLE|PDH_FMT_NOCAP100))return PDH_INVALID_ARGUMENT;
  if(wcsstr(p,L"GPU Engine")){swprintf(nm[0],100,L"pid_%lu_luid_0x00000000_0x0000D1A5_phys_0_eng_0_engtype_3D",fg());v[0]=71.5;swprintf(nm[1],100,L"pid_%lu_luid_0x00000000_0x0000D1A5_phys_0_eng_2_engtype_VideoDecode",fg());v[1]=9;k=2;}
  else if(wcsstr(p,L"Process Memory")){swprintf(nm[0],100,L"pid_%lu_luid_0x00000000_0x0000D1A5_phys_0",fg());v[0]=3.5*1073741824;k=1;}
  else if(wcsstr(p,L"Adapter")){wcscpy(nm[0],L"luid_0x00000000_0x0000D1A5_phys_0");v[0]=5e9;k=1;}
  else if(wcsstr(p,L"PhysicalDisk")){wcscpy(nm[0],L"0 C:");v[0]=81;wcscpy(nm[1],L"_Total");v[1]=0;k=2;}
  else if(wcsstr(p,L"Energy Meter")){wcscpy(nm[0],L"RAPL_Package0_PKG");v[0]=61500;wcscpy(nm[1],L"RAPL_Package0_Core0_CORE");v[1]=9000;wcscpy(nm[2],L"RAPL_Package0_DRAM");v[2]=3000;k=3;}
  else{wcscpy(nm[0],L"_Total");v[0]=121;k=1;}
  DWORD need=k*sizeof(*it);for(int i=0;i<k;i++)need+=2*(DWORD)(wcslen(nm[i])+1); if(*sz<need||!it){*sz=need;return PDH_MORE_DATA;}
  wchar_t*s=(wchar_t*)(it+k);for(int i=0;i<k;i++){wcscpy(s,nm[i]);it[i].szName=s;s+=wcslen(s)+1;it[i].FmtValue.CStatus=0;it[i].FmtValue.doubleValue=v[i];} *n=k;*sz=need;return 0;}

// ---- NVIDIA ----
X int f_nvmlInit_v2(){return 0;}
X int f_nvmlDeviceGetHandleByIndex_v2(unsigned i,void**d){*d=(void*)0x77;return 0;}
X int f_nvmlDeviceGetName(void*d,char*b,unsigned n){strcpy(b,"NVIDIA Stand-in");return 0;}
X int f_nvmlDeviceGetTemperature(void*d,int s,unsigned*v){*v=63;return d==(void*)0x77?0:2;}
X int f_nvmlDeviceGetPowerUsage(void*d,unsigned*v){*v=182000;return 0;}
X int f_nvmlDeviceGetClockInfo(void*d,int t,unsigned*v){*v=2610;return 0;}
X int f_nvmlDeviceGetMemoryInfo(void*d,unsigned long long*m){m[0]=12878610432ull;m[1]=8000000000ull;m[2]=4878610432ull;return 0;}
X int f_nvmlDeviceGetBAR1MemoryInfo(void*d,unsigned long long*m){m[0]=268435456ull;m[1]=200000000ull;m[2]=68435456ull;return 0;}
X int f_nvmlDeviceGetCurrPcieLinkWidth(void*d,unsigned*v){*v=8;return 0;}
X int f_nvmlDeviceGetMaxPcieLinkWidth(void*d,unsigned*v){*v=16;return 0;}
X int f_nvmlDeviceGetCurrentClocksThrottleReasons(void*d,unsigned long long*t){*t=4;return 0;}
#include <winsock2.h>
#include <ws2ipdef.h>
#include <iphlpapi.h>
#include <icmpapi.h>
#include <netioapi.h>
// A few pretend neighbours, by the last number of the address.
X DWORD WINAPI f_ResolveIpNetEntry2(PMIB_IPNET_ROW2 r,const SOCKADDR_INET*s){
  static volatile LONG n; unsigned char*a=(void*)&r->Address.Ipv4.sin_addr;
  if(r->Address.si_family!=AF_INET||!r->InterfaceIndex||r->PhysicalAddressLength||s){L("BAD ROW family %u index %lu len %lu\n",r->Address.si_family,r->InterfaceIndex,r->PhysicalAddressLength);return ERROR_INVALID_PARAMETER;}
  if(InterlockedIncrement(&n)<4)L("Resolve %u.%u.%u.%u on %lu\n",a[0],a[1],a[2],a[3],r->InterfaceIndex);
  Sleep(40);
  static const unsigned char m[][7]={{20,0xf0,0xf6,0xc1,0,0,0x20},{77,0x18,0xfe,0x34,0,0,0x77},{99,0x4a,0x11,0xc2,0,0,0x99}};
  for(int i=0;i<3;i++)if(a[3]==m[i][0]){memcpy(r->PhysicalAddress,m[i]+1,6);r->PhysicalAddressLength=6;r->State=NlnsReachable;return 0;}
  return ERROR_BAD_NET_NAME;}
static void sa4(SOCKADDR_IN*s,int a,int b,int c,int d){memset(s,0,sizeof*s);s->sin_family=AF_INET;unsigned char*p=(void*)&s->sin_addr;p[0]=a;p[1]=b;p[2]=c;p[3]=d;}
X ULONG WINAPI f_GetAdaptersAddresses(ULONG fam,ULONG fl,PVOID res,PIP_ADAPTER_ADDRESSES p,PULONG n){
  typedef struct{IP_ADAPTER_ADDRESSES_LH a;IP_ADAPTER_UNICAST_ADDRESS_LH u;IP_ADAPTER_GATEWAY_ADDRESS_LH g;SOCKADDR_IN us,gs;WCHAR nm[32];}B;
  if(*n<3*sizeof(B)){*n=3*sizeof(B);return ERROR_BUFFER_OVERFLOW;}
  if(!(fl&GAA_FLAG_INCLUDE_GATEWAYS))L("BAD FLAGS %lx\n",fl);
  memset(p,0,3*sizeof(B));B*b=(B*)p;
  for(int i=0;i<3;i++){IP_ADAPTER_ADDRESSES_LH*a=&b[i].a;a->Length=sizeof*a;a->IfIndex=i==1?14:100+i;a->Next=i<2?&b[i+1].a:0;
    a->IfType=i==0?IF_TYPE_PROP_VIRTUAL:i==1?IF_TYPE_ETHERNET_CSMACD:IF_TYPE_IEEE80211;a->OperStatus=IfOperStatusUp;a->Ipv4Metric=i==0?1:i==1?25:50;
    a->TransmitLinkSpeed=i==0?~0ull:1000000000ull;a->ReceiveLinkSpeed=i==0?~0ull:2500000000ull;
    if(i){a->PhysicalAddressLength=6;memcpy(a->PhysicalAddress,"\x04\x7c\x16\0\0\5",6);a->PhysicalAddress[4]=i;}
    a->FriendlyName=b[i].nm;wcscpy(b[i].nm,i==0?L"My VPN":i==1?L"Ethernet":L"Wi-Fi");
    a->FirstUnicastAddress=&b[i].u;b[i].u.Length=sizeof b[i].u;b[i].u.OnLinkPrefixLength=i==0?16:24;b[i].u.Address.lpSockaddr=(void*)&b[i].us;b[i].u.Address.iSockaddrLength=16;
    a->FirstGatewayAddress=&b[i].g;b[i].g.Length=sizeof b[i].g;b[i].g.Address.lpSockaddr=(void*)&b[i].gs;b[i].g.Address.iSockaddrLength=16;
    if(i==0){sa4(&b[i].us,10,8,0,2);sa4(&b[i].gs,10,8,0,1);}else{sa4(&b[i].us,192,168,76+i,5);sa4(&b[i].gs,192,168,76+i,1);}}
  return 0;}
X DWORD WINAPI f_GetIpNetTable2(ADDRESS_FAMILY f,PMIB_IPNET_TABLE2*t){
  if(f!=AF_INET)return 87;MIB_IPNET_TABLE2*m=calloc(1,sizeof(ULONG64)+4*sizeof(MIB_IPNET_ROW2));m->NumEntries=4;
  for(int i=0;i<4;i++){MIB_IPNET_ROW2*r=&m->Table[i];sa4(&r->Address.Ipv4,192,168,77,i==0?1:i==1?20:i==2?33:255);r->InterfaceIndex=i==2?100:14;r->PhysicalAddressLength=6;
    memcpy(r->PhysicalAddress,i==0?"\xc0\xc9\xe3\0\0\1":i==3?"\xff\xff\xff\xff\xff\xff":"\xf0\xf6\xc1\0\0\x20",6);r->State=i==1?NlnsStale:NlnsReachable;}
  *t=m;return 0;}
X void WINAPI f_FreeMibTable(PVOID p){free(p);}
// Pings, steered by the first letter in C:\\standin\\ping.txt: u all fine, i both
// internet addresses drop 3 seconds in 5, o only 1.1.1.1 is silent, l the router drops too.
static volatile LONG asked[5];
X HANDLE WINAPI f_IcmpCreateFile(){return (HANDLE)0x55;}
X DWORD WINAPI f_IcmpSendEcho(HANDLE h,IPAddr to,LPVOID d,WORD n,PIP_OPTION_INFORMATION o,LPVOID b,DWORD sz,DWORD wait){
  unsigned char*a=(void*)&to;PICMP_ECHO_REPLY r=b;char m='u';FILE*f=fopen("C:\\standin\\ping.txt","r");if(f){m=(char)fgetc(f);fclose(f);}
  int k=to==inet_addr("1.1.1.1")?1:to==inet_addr("9.9.9.9")?2:to==inet_addr("100.64.0.9")?3:a[3]==1?0:4;
  LONG c=InterlockedIncrement(&asked[k]);if(k==4||n!=8||sz<sizeof(*r)+8+8||h!=(HANDLE)0x55)L("BAD PING %u.%u.%u.%u n=%u sz=%lu\n",a[0],a[1],a[2],a[3],n,sz);
  if(c<3||c%60==0)L("Ping %u.%u.%u.%u number %ld, wait %lu, ttl %d, mode %c\n",a[0],a[1],a[2],a[3],c,wait,o?o->Ttl:0,m);
  memset(r,0,sizeof*r);
  if(o&&o->Ttl==2){Sleep(7);r->Address=inet_addr("100.64.0.9");r->Status=IP_TTL_EXPIRED_TRANSIT;return 1;}
  FILETIME ft;GetSystemTimeAsFileTime(&ft);ULONGLONG s=(((ULONGLONG)ft.dwHighDateTime<<32)|ft.dwLowDateTime)/10000000;
  int off=m!='u'&&s%5<3,lost=(k==1&&(m=='o'||off&&m!='u'))||(k==2&&off&&m!='o')||(k==0&&off&&m=='l');
  if(lost){Sleep(wait);SetLastError(IP_REQ_TIMED_OUT);return 0;}
  Sleep(k==0?1:k==3?7:20);r->Address=to;r->RoundTripTime=k?20:1;r->DataSize=8;r->Status=IP_SUCCESS;return 1;}

// ---- settings Tuning reads: the power plan, the graphics card's limits, the SSD's link, the Wi-Fi ----
static const GUID plan0={0x381b4222,0xf694,0x41f0,{0x96,0x85,0xff,0x5b,0xb2,0x60,0xdf,0x2e}};
static const GUID gGroup[3]={{0x501a4d13,0x42af,0x4429,{0x9f,0xd1,0xa8,0x21,0x8c,0x26,0x8e,0x20}},{0x0012ee47,0x9041,0x4b5d,{0x9b,0x77,0x53,0x5f,0xba,0x8b,0x14,0x42}},{0x19cbb8fa,0x5279,0x450e,{0x9f,0xac,0x8a,0x3d,0x5f,0xed,0xd0,0xc1}}};
static const GUID gName[3]={{0xee12f906,0xd277,0x404b,{0xb6,0xda,0xe5,0xfa,0x1a,0x57,0x6d,0xf5}},{0xfc95af4d,0x40e7,0x4b6d,{0x83,0x5a,0x56,0xd1,0x31,0xdb,0xc8,0x0e}},{0x12bbebe6,0x58d6,0x4636,{0x95,0xbb,0x32,0x17,0xef,0x86,0x7c,0x1a}}};
static DWORD planV[3]={1,15,2};
static int planAt(const GUID*p,const GUID*g,const GUID*n){if(memcmp(p,&plan0,16))return -1;for(int i=0;i<3;i++)if(!memcmp(g,&gGroup[i],16)&&!memcmp(n,&gName[i],16))return i;return -1;}
X DWORD WINAPI f_PowerGetActiveScheme(HKEY k,GUID**g){*g=LocalAlloc(0,16);memcpy(*g,&plan0,16);return 0;}
X DWORD WINAPI f_PowerSetActiveScheme(HKEY k,const GUID*g){return memcmp(g,&plan0,16)?2:0;}
X DWORD WINAPI f_PowerReadFriendlyName(HKEY k,const GUID*p,const GUID*g,const GUID*n,PUCHAR b,LPDWORD z){wcscpy((wchar_t*)b,L"Balanced");*z=18;return 0;}
X DWORD WINAPI f_PowerReadACValueIndex(HKEY k,const GUID*p,const GUID*g,const GUID*n,LPDWORD v){int i=planAt(p,g,n);if(i<0)return 2;*v=planV[i];return 0;}
X DWORD WINAPI f_PowerWriteACValueIndex(HKEY k,const GUID*p,const GUID*g,const GUID*n,DWORD v){int i=planAt(p,g,n);if(i<0)return 2;planV[i]=v;return 0;}

X int f_nvmlDeviceGetPowerManagementLimit(void*d,unsigned*v){*v=220000;return 0;}
X int f_nvmlDeviceGetPowerManagementDefaultLimit(void*d,unsigned*v){*v=220000;return 0;}
X int f_nvmlDeviceGetPowerManagementLimitConstraints(void*d,unsigned*a,unsigned*b){*a=100000;*b=242000;return 0;}
X int f_nvmlDeviceGetGpcClkVfOffset(void*d,int*v){*v=-45;return 0;}

static const GUID gPciKey={0x3ab22e31,0x8264,0x4b4e,{0x9a,0xf5,0xa8,0xd2,0xd8,0xe3,0x3e,0x62}};
X CONFIGRET WINAPI f_CM_Locate_DevNodeW(PDEVINST d,DEVINSTID_W id,ULONG f){if(!wcsstr(id,L"NVME"))return CR_NO_SUCH_DEVNODE;*d=11;return CR_SUCCESS;}
X CONFIGRET WINAPI f_CM_Get_Parent(PDEVINST p,DEVINST d,ULONG f){if(d<11||d>12)return CR_NO_SUCH_DEVNODE;*p=d+1;return CR_SUCCESS;}
X CONFIGRET WINAPI f_CM_Get_DevNode_PropertyW(DEVINST d,const DEVPROPKEY*k,DEVPROPTYPE*t,PBYTE b,PULONG n,ULONG f){
  if(memcmp(&k->fmtid,&gPciKey,16)||*n<4||d<12)return CR_NO_SUCH_VALUE;
  DWORD v; switch(k->pid){case 9:v=3;break;case 10:v=4;break;case 11:v=d==12?5:4;break;case 12:v=d==12?4:16;break;default:return CR_NO_SUCH_VALUE;}
  *t=DEVPROP_TYPE_UINT32;*n=4;memcpy(b,&v,4);return CR_SUCCESS;}

static const BYTE homeMac[6]={0x10,0x20,0x30,0x40,0x50,0x60};
X DWORD WINAPI f_WlanOpenHandle(DWORD v,PVOID r,PDWORD got,PHANDLE h){*got=2;*h=(HANDLE)0x99;return 0;}
X DWORD WINAPI f_WlanCloseHandle(HANDLE h,PVOID r){return 0;}
X void WINAPI f_WlanFreeMemory(PVOID p){free(p);}
X DWORD WINAPI f_WlanEnumInterfaces(HANDLE h,PVOID r,PWLAN_INTERFACE_INFO_LIST*l){WLAN_INTERFACE_INFO_LIST*x=calloc(1,sizeof*x);x->dwNumberOfItems=1;x->InterfaceInfo[0].InterfaceGuid=plan0;x->InterfaceInfo[0].isState=wlan_interface_state_connected;*l=x;return 0;}
static int hidden(){FILE*f=fopen("C:\\standin\\nolocation","r");if(f)fclose(f);return f!=0;}
X DWORD WINAPI f_WlanQueryInterface(HANDLE h,const GUID*g,WLAN_INTF_OPCODE op,PVOID r,PDWORD n,PVOID*d,PWLAN_OPCODE_VALUE_TYPE t){
  if(h!=(HANDLE)0x99||memcmp(g,&plan0,16))return ERROR_INVALID_PARAMETER;
  if(op==wlan_intf_opcode_channel_number){*n=4;*d=malloc(4);*(ULONG*)*d=36;return 0;}
  if(op!=wlan_intf_opcode_current_connection)return ERROR_NOT_SUPPORTED;
  if(hidden())return ERROR_ACCESS_DENIED;
  WLAN_CONNECTION_ATTRIBUTES*c=calloc(1,sizeof*c);memcpy(c->wlanAssociationAttributes.dot11Bssid,homeMac,6);*n=sizeof*c;*d=c;return 0;}
X DWORD WINAPI f_WlanGetNetworkBssList(HANDLE h,const GUID*g,const PDOT11_SSID s,DOT11_BSS_TYPE t,WINBOOL sec,PVOID r,PWLAN_BSS_LIST*out){
  if(h!=(HANDLE)0x99||memcmp(g,&plan0,16)||s||t!=dot11_BSS_type_any)return ERROR_INVALID_PARAMETER;
  if(hidden())return ERROR_ACCESS_DENIED;
  static const BYTE ie80[]={61,3,36,1,0,192,3,1,42,0}, ie20[]={61,3,1,0,0};
  int n=4; size_t top=sizeof(WLAN_BSS_LIST)+(n-1)*sizeof(WLAN_BSS_ENTRY); WLAN_BSS_LIST*l=calloc(1,top+n*16); BYTE*tail=(BYTE*)l+top;
  l->dwNumberOfItems=n; l->dwTotalSize=top+n*16;
  for(int i=0;i<n;i++){WLAN_BSS_ENTRY*e=&l->wlanBssEntries[i]; const BYTE*ie=i==3?ie20:ie80; int z=i==3?sizeof ie20:sizeof ie80;
    memcpy(e->dot11Bssid,homeMac,6); if(i==1)e->dot11Bssid[0]|=2; if(i>1)e->dot11Bssid[3]=i; // the second is the router's own guest network
    e->lRssi=i?-60-i:-48; e->ulChCenterFrequency=i==3?2412000:5180000; memcpy(tail+i*16,ie,z); e->ulIeOffset=(ULONG)(tail+i*16-(BYTE*)e); e->ulIeSize=z;}
  *out=l;return 0;}

param([Parameter(Mandatory=$true)][string]$Spec)
$ErrorActionPreference = 'Stop'
$jobSpec = Get-Content -LiteralPath $Spec -Raw -Encoding UTF8 | ConvertFrom-Json
Add-Type -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;
public static class GatewayTestJob {
  [StructLayout(LayoutKind.Sequential)] struct Security { public int length; public IntPtr descriptor; public int inherit; }
  [StructLayout(LayoutKind.Sequential, CharSet=CharSet.Unicode)] struct Startup {
    public int size; public string reserved, desktop, title;
    public uint x,y,xsize,ysize,xchars,ychars,fill,flags; public ushort show,reserved2;
    public IntPtr reservedPtr, input, output, error;
  }
  [StructLayout(LayoutKind.Sequential)] struct ProcessInfo { public IntPtr process, thread; public uint pid, tid; }
  [StructLayout(LayoutKind.Sequential)] struct BasicLimit {
    public long processTime,jobTime; public uint flags; public UIntPtr min,max; public uint active;
    public UIntPtr affinity; public uint priority,scheduling;
  }
  [StructLayout(LayoutKind.Sequential)] struct IOCount { public ulong readOps,writeOps,otherOps,readBytes,writeBytes,otherBytes; }
  [StructLayout(LayoutKind.Sequential)] struct ExtendedLimit { public BasicLimit basic; public IOCount io; public UIntPtr processMemory,jobMemory,peakProcess,peakJob; }
  [StructLayout(LayoutKind.Sequential)] struct Accounting { public long user,kernel,periodUser,periodKernel; public uint faults,total,active,terminated; }
  [DllImport("kernel32.dll", CharSet=CharSet.Unicode, SetLastError=true)] static extern IntPtr CreateJobObject(IntPtr a, string name);
  [DllImport("kernel32.dll", SetLastError=true)] static extern bool SetInformationJobObject(IntPtr job,int kind,ref ExtendedLimit value,uint size);
  [DllImport("kernel32.dll", SetLastError=true)] static extern bool QueryInformationJobObject(IntPtr job,int kind,ref Accounting value,uint size,IntPtr length);
  [DllImport("kernel32.dll", SetLastError=true)] static extern bool AssignProcessToJobObject(IntPtr job,IntPtr process);
  [DllImport("kernel32.dll", SetLastError=true)] static extern bool TerminateJobObject(IntPtr job,uint code);
  [DllImport("kernel32.dll", SetLastError=true)] static extern bool TerminateProcess(IntPtr process,uint code);
  [DllImport("kernel32.dll", SetLastError=true)] static extern uint ResumeThread(IntPtr thread);
  [DllImport("kernel32.dll", SetLastError=true)] static extern uint WaitForSingleObject(IntPtr value,uint timeout);
  [DllImport("kernel32.dll", SetLastError=true)] static extern bool GetExitCodeProcess(IntPtr process,out uint code);
  [DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr value);
  [DllImport("kernel32.dll", CharSet=CharSet.Unicode, SetLastError=true)] static extern IntPtr CreateFile(string file,uint access,uint share,ref Security security,uint disposition,uint flags,IntPtr template);
  [DllImport("kernel32.dll", EntryPoint="CreateProcessW", CharSet=CharSet.Unicode, ExactSpelling=true, SetLastError=true)] static extern bool CreateProcess(string app,StringBuilder line,IntPtr pa,IntPtr ta,bool inherit,uint flags,IntPtr env,string cwd,ref Startup startup,out ProcessInfo process);
  public sealed class Result {
    public uint pid; public string executable, startedAt; public string[] argv;
    public uint exitCode; public bool timedOut, forcedTermination, jobJoined, primaryJoined;
    public uint totalProcesses; public double elapsedMs;
  }
  static void Check(bool value,string operation) { if(!value) { int code=Marshal.GetLastWin32Error(); throw new System.ComponentModel.Win32Exception(code,operation+"; Win32="+code); } }
  static string Quote(string value) {
    StringBuilder result=new StringBuilder("\""); int slashes=0;
    foreach(char ch in value) {
      if(ch=='\\') { slashes++; continue; }
      if(ch=='\"') result.Append('\\',slashes*2+1); else result.Append('\\',slashes);
      result.Append(ch); slashes=0;
    }
    result.Append('\\',slashes*2); return result.Append('"').ToString();
  }
  static Accounting Count(IntPtr job) {
    Accounting count=new Accounting(); Check(QueryInformationJobObject(job,1,ref count,(uint)Marshal.SizeOf(typeof(Accounting)),IntPtr.Zero),"query owned job"); return count;
  }
  public static Result Run(string executable,string[] args,string cwd,string input,string output,string error,int timeout) {
    IntPtr job=CreateJobObject(IntPtr.Zero,null), stdin=IntPtr.Zero,stdout=IntPtr.Zero,stderr=IntPtr.Zero;
    Check(job!=IntPtr.Zero,"create job"); ProcessInfo process=new ProcessInfo(); Result result=new Result(); Stopwatch clock=Stopwatch.StartNew();
    try {
      ExtendedLimit limit=new ExtendedLimit(); limit.basic.flags=0x2000;
      Check(SetInformationJobObject(job,9,ref limit,(uint)Marshal.SizeOf(typeof(ExtendedLimit))),"set kill-on-job-close");
      Security security=new Security(); security.length=Marshal.SizeOf(typeof(Security)); security.inherit=1;
      stdin=CreateFile(input,0x80000000,3,ref security,3,0,IntPtr.Zero);
      stdout=CreateFile(output,0x40000000,3,ref security,2,0,IntPtr.Zero);
      stderr=CreateFile(error,0x40000000,3,ref security,2,0,IntPtr.Zero);
      Check(stdin!=new IntPtr(-1)&&stdout!=new IntPtr(-1)&&stderr!=new IntPtr(-1),"open owned I/O");
      Startup startup=new Startup(); startup.size=Marshal.SizeOf(typeof(Startup)); startup.flags=0x100; startup.input=stdin;startup.output=stdout;startup.error=stderr;
      StringBuilder line=new StringBuilder(Quote(executable)); foreach(string arg in args) line.Append(" ").Append(Quote(arg));
      // 中文注释：先暂停创建，再放入 job，最后恢复，消除子孙进程逃逸的分配竞态。
      Check(CreateProcess(executable,line,IntPtr.Zero,IntPtr.Zero,true,0x08000004,IntPtr.Zero,cwd,ref startup,out process),"create suspended owned process");
      result.pid=process.pid; result.executable=executable; result.argv=args; result.startedAt=DateTime.UtcNow.ToString("O");
      Check(AssignProcessToJobObject(job,process.process),"assign owned process");
      Check(ResumeThread(process.thread)!=0xffffffff,"resume owned process");
      while(true) {
        Accounting count=Count(job); result.totalProcesses=count.total;
        if(count.active==0) { result.jobJoined=true; break; }
        if(clock.ElapsedMilliseconds>=timeout) { result.timedOut=true;result.forcedTermination=true;Check(TerminateJobObject(job,124),"terminate owned job");break; }
        Thread.Sleep(10);
      }
      if(!result.jobJoined) {
        Stopwatch drain=Stopwatch.StartNew();
        while(drain.ElapsedMilliseconds<5000) { if(Count(job).active==0) { result.jobJoined=true;break; } Thread.Sleep(10); }
      }
      result.primaryJoined=WaitForSingleObject(process.process,5000)==0;
      Check(GetExitCodeProcess(process.process,out result.exitCode),"read actual exit code");
      result.elapsedMs=clock.Elapsed.TotalMilliseconds; return result;
    } finally {
      if(!result.jobJoined) { TerminateJobObject(job,125); if(process.process!=IntPtr.Zero) { TerminateProcess(process.process,125);WaitForSingleObject(process.process,5000); } }
      if(process.thread!=IntPtr.Zero) CloseHandle(process.thread);
      if(process.process!=IntPtr.Zero) CloseHandle(process.process);
      foreach(IntPtr handle in new IntPtr[]{stdin,stdout,stderr}) if(handle!=IntPtr.Zero&&handle!=new IntPtr(-1)) CloseHandle(handle);
      CloseHandle(job);
    }
  }
}
'@
$record = [GatewayTestJob]::Run($jobSpec.executable, [string[]]$jobSpec.args, $jobSpec.cwd, $jobSpec.input, $jobSpec.output, $jobSpec.error, [int]$jobSpec.timeoutMs)
$record | ConvertTo-Json -Depth 8 -Compress | Set-Content -LiteralPath $jobSpec.result -Encoding UTF8

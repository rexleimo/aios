param([Parameter(Mandatory=$true)][string]$Spec)
$ErrorActionPreference = 'Stop'
$jobSpec = Get-Content -LiteralPath $Spec -Raw -Encoding UTF8 | ConvertFrom-Json
Add-Type -TypeDefinition @'
using System;
using System.Diagnostics;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;
public static class SurfacesTestJob {
  [StructLayout(LayoutKind.Sequential)] struct BasicLimit {
    public long processTime,jobTime; public uint flags; public UIntPtr min,max; public uint active;
    public UIntPtr affinity; public uint priority,scheduling;
  }
  [StructLayout(LayoutKind.Sequential)] struct IOCount { public ulong readOps,writeOps,otherOps,readBytes,writeBytes,otherBytes; }
  [StructLayout(LayoutKind.Sequential)] struct ExtendedLimit { public BasicLimit basic; public IOCount io; public UIntPtr processMemory,jobMemory,peakProcess,peakJob; }
  [StructLayout(LayoutKind.Sequential)] struct Accounting { public long user,kernel,periodUser,periodKernel; public uint faults,total,active,terminated; }
  [DllImport("kernel32.dll", CharSet=CharSet.Unicode, SetLastError=true)] static extern IntPtr CreateJobObject(IntPtr a,string name);
  [DllImport("kernel32.dll", SetLastError=true)] static extern bool SetInformationJobObject(IntPtr job,int kind,IntPtr value,uint size);
  [DllImport("kernel32.dll", SetLastError=true)] static extern bool QueryInformationJobObject(IntPtr job,int kind,IntPtr value,uint size,IntPtr length);
  [DllImport("kernel32.dll", SetLastError=true)] static extern bool AssignProcessToJobObject(IntPtr job,IntPtr process);
  [DllImport("kernel32.dll", SetLastError=true)] static extern bool TerminateJobObject(IntPtr job,uint code);
  [DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr value);
  public sealed class Result {
    public int ownerPID; public int ownerExitCode; public string infrastructureError;
    public bool timedOut,outputLimit,jobJoined,primaryJoined,admitted;
    public uint totalProcesses; public double elapsedMs;
  }
  static void Check(bool value,string operation) {
    if(!value) throw new System.ComponentModel.Win32Exception(Marshal.GetLastWin32Error(),operation);
  }
  static Accounting Count(IntPtr job) {
    IntPtr buffer=Marshal.AllocHGlobal(48);
    try {
      Check(QueryInformationJobObject(job,1,buffer,48,IntPtr.Zero),"query owned job accounting");
      Accounting count=new Accounting();count.total=(uint)Marshal.ReadInt32(buffer,36);count.active=(uint)Marshal.ReadInt32(buffer,40);return count;
    } finally {Marshal.FreeHGlobal(buffer);}
  }
  static string Quote(string value) {
    StringBuilder result=new StringBuilder("\""); int slashes=0;
    foreach(char ch in value) {
      if(ch=='\\') { slashes++; continue; }
      result.Append('\\',ch=='"'?slashes*2+1:slashes); result.Append(ch); slashes=0;
    }
    return result.Append('\\',slashes*2).Append('"').ToString();
  }
  public static Result Run(string node,string worker,string spec,string ready,string output,string error,string cwd,int timeout,int maximum) {
    IntPtr job=CreateJobObject(IntPtr.Zero,null); Check(job!=IntPtr.Zero,"create owned job");
    Process owner=null; Result result=new Result(); Stopwatch clock=Stopwatch.StartNew();
    try {
      ExtendedLimit limit=new ExtendedLimit();limit.basic.flags=0x2000;
      IntPtr limits=Marshal.AllocHGlobal(Marshal.SizeOf(typeof(ExtendedLimit)));
      try {Marshal.StructureToPtr(limit,limits,false);Check(SetInformationJobObject(job,9,limits,(uint)Marshal.SizeOf(typeof(ExtendedLimit))),"set kill-on-close");}
      finally {Marshal.FreeHGlobal(limits);}
      ProcessStartInfo start=new ProcessStartInfo(node,Quote(worker)+" "+Quote(spec));
      start.UseShellExecute=false;start.CreateNoWindow=true;start.WorkingDirectory=cwd;start.RedirectStandardInput=true;
      owner=Process.Start(start);result.ownerPID=owner.Id;
      // ASCII source is mandatory for Windows PowerShell 5 script decoding.
      // Pinned worker cannot create the target before the GO line.
      Check(AssignProcessToJobObject(job,owner.Handle),"assign gated transport worker");
      Check(Count(job).active>=1,"assigned worker absent from actual Job process list");
      while(!File.Exists(ready)) {
        if(owner.HasExited || clock.ElapsedMilliseconds>=timeout) throw new Exception("gated worker readiness failed");
        Thread.Sleep(10);
      }
      owner.StandardInput.Write("GO\n");owner.StandardInput.Flush();owner.StandardInput.Close();result.admitted=true;
      while(true) {
        Accounting count=Count(job);result.totalProcesses=count.total;
        result.outputLimit=(File.Exists(output)&&new FileInfo(output).Length>maximum)||(File.Exists(error)&&new FileInfo(error).Length>maximum);
        if(count.active==0) {result.jobJoined=true;break;}
        if(clock.ElapsedMilliseconds>=timeout || result.outputLimit) {
          result.timedOut=clock.ElapsedMilliseconds>=timeout;Check(TerminateJobObject(job,124),"terminate owned job");break;
        }
        Thread.Sleep(10);
      }
      return result;
    } catch(Exception failure) {result.infrastructureError=failure.Message;return result;}
    finally {
      if(!result.jobJoined) {
        TerminateJobObject(job,125);
        if(owner!=null && !owner.HasExited) owner.Kill();
        Stopwatch drain=Stopwatch.StartNew();
        while(drain.ElapsedMilliseconds<5000) {if(Count(job).active==0) {result.jobJoined=true;break;}Thread.Sleep(10);}
      }
      if(owner!=null) {result.primaryJoined=owner.WaitForExit(5000);if(result.primaryJoined) result.ownerExitCode=owner.ExitCode;owner.Dispose();}
      else result.primaryJoined=true;
      result.elapsedMs=clock.Elapsed.TotalMilliseconds;CloseHandle(job);
    }
  }
}
'@
$record = [SurfacesTestJob]::Run($jobSpec.ownerNode,$jobSpec.worker,$Spec,$jobSpec.ready,$jobSpec.output,$jobSpec.error,$jobSpec.cwd,[int]$jobSpec.timeoutMs,[int]$jobSpec.maxOutputBytes)
$record | ConvertTo-Json -Depth 8 -Compress | Set-Content -LiteralPath $jobSpec.result -Encoding UTF8

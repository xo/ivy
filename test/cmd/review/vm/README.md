# The VMs of the review

The review compares ivy with Microsoft Office, with the XPS and GDI+ code of
Windows, and with Pages, Keynote and Numbers. These programs do not run on
Linux, so two VMs on the incus of the host of a maintainer run them. The
scripts here prepare the VMs, copy the corpus into them, run the exports,
and copy the results into the cache of the review.

| VM | System | Programs |
| --- | --- | --- |
| `ivy-win11` | Windows 11 Pro | Office LTSC Professional Plus 2024, with the fonts Aptos. Visio LTSC Professional 2024. The XPS stack of WPF. GDI+ |
| `ivy-win11-pub` | Windows 11 Pro | Publisher LTSC 2021 |
| `ivy-macos` | macOS 15 on Intel | Pages, Keynote and Numbers 12.1, with the signature of the App Store |

Office LTSC 2024 has no Publisher, and Publisher LTSC 2021 cannot share a
computer with it. The Office Deployment Tool refuses it with "This product
can't be installed on the selected update channel". So Publisher has a VM of
its own, `ivy-win11-pub`.

## How the VMs were made

On 2026-11-17 the VMs were copied from snapshots of the VMs of the topi
project on the same host, into the incus project `ivy`:

```sh
incus project create ivy -c features.images=false -c features.networks=false -c features.profiles=true
incus profile copy macos macos --project topi --target-project ivy
incus profile copy topi-windows11 windows11 --project topi --target-project ivy
incus copy topi-win11/clean-with-agent ivy-win11 --project topi --target-project ivy -p windows11
incus init --empty --vm ivy-macos --project ivy -p default -p macos -c image.os=macOS -c limits.cpu=4 -c limits.memory=8GiB -d root,size=80GiB
sudo cp --reflink=always /var/lib/incus/storage-pools/default/virtual-machines-snapshots/topi_topi-macos/setup-done/root.img /var/lib/incus/virtual-machines/ivy_ivy-macos/root.img
sudo cp --reflink=always /var/lib/incus/storage-pools/default/virtual-machines-snapshots/topi_topi-macos/setup-done/OVMF_VARS.4m.fd /var/lib/incus/virtual-machines/ivy_ivy-macos/OVMF_VARS.4m.fd
```

A copy of the macOS VM with `incus copy` did not start. Incus 7.6 puts a
qcow2 layer, `image_metadata/root.qcow2`, over the raw disk of a VM, and
passes its data file to QEMU as the fdset `incus_root-raw`. The QEMU
scriptlet of the profile `macos` looked for `incus_root_raw`, with an
underscore. It did not find the fdset, so QEMU opened the path of the data
file that the qcow2 file records, in a folder that only root can read. The
profile `macos` of the project ivy accepts both names:

```
data_file = find_fdset(node_name + '-raw') or find_fdset(node_name + '_raw')
```

The profile of the project topi is unchanged.

The copy also had the IDs of topi-macos: the serial number, the serial
number of the board (MLB), the system UUID and the ROM. These IDs are the
sample values of the public guides for OpenCore, the boot loader that starts
macOS in the VM. With them, the App Store refused the sign-in with an
unknown error. The IDs are in `EFI/OC/config.plist` on the EFI partition of
the VM. OpenCore Vault is `Secure`, so OpenCore boots only a `config.plist`
that a vault signs. The vault key is in `OpenCore.efi`, and the Secure Boot
key of the profile signs `OpenCore.efi`. ivy-macos got IDs of its own in
these steps:

1. Make a serial number and an MLB for iMacPro1,1 with `macserial` of the
   tree of the `orchard` container (project `default`), and a UUID with
   `uuidgen`. The ROM is the MAC address of `en0`.
2. Mount the EFI partition of ivy-macos, `/dev/disk0s1`, and copy its
   `EFI/OC` folder out. Write the new IDs into its `config.plist`.
3. In a temporary folder of the `orchard` container, outside its tree, put
   that folder with an unsigned `OpenCore.efi` from
   `audk/Build/OpenCorePkg/RELEASE_GCC/X64`. Run
   `audk/OpenCorePkg/Utilities/CreateVault/sign.command` on it, and sign
   `OpenCore.efi` with `sbsign` and `sb.key` and `sb.crt` of the tree, as
   `./orchard package --sign` does.
4. Copy `config.plist`, `OpenCore.efi`, `vault.plist` and `vault.sig` into
   `EFI/OC` of ivy-macos. Stop the VM fully and start it.

The EFI folder from before the change is in
`test/review/cache/vm/ivy-macos-efi-before-ids.tar`, which git ignores. The
tree of `orchard` and topi-macos are unchanged.

With the new IDs, the App Store still refused the sign-in. The scriptlet
moved the VirtIO network card of Incus to a USB card, so macOS did not
report `en0` as built in. macOS 15 has a driver for the VirtIO card,
`AppleVirtIONetwork`, so the scriptlet of the profile `macos` of the project
ivy leaves the card on PCI. It moves the card to USB only when the instance
sets `user.macos.usb_network` to `true`. The profile from before this change
is in `test/review/cache/vm/macos-profile-before-pci-network.yaml`. Before
the first start with the PCI card, `NetworkInterfaces.plist` in
`/Library/Preferences/SystemConfiguration` was moved to
`/Users/user/ivy/backup`, so that macOS names the new card `en0`.

The VM has not started with the PCI card yet. The host stopped before the
check. If macOS does not boot or has no network, set
`user.macos.usb_network` to `true` on ivy-macos, and the VM starts as
before.

The profile `windows11` gives 8 CPUs, 12 GiB, Secure Boot and a TPM. The
profile `macos` holds the QEMU scriptlet that macOS needs. The default
profile of the project connects the VMs to the bridge `incusbr0`. The user of
both VMs is `user`, which logs in by itself at boot.

The Windows copy was renamed IVY-WIN11. The clock of the host's RTC is local
time, so `RealTimeIsUniversal` is 0. `incus restart` does not restart
Windows, so the scripts shut it down from inside. Do not run a copy and its
topi VM at the same time.

On 2026-12-09 `ivy-win11-pub` was copied from the snapshot `base` of
ivy-win11, which has no Office. The copy on btrfs takes almost no disk.
In the copy, the password of `user` does not expire, Fast Startup is off,
and the name of the computer is IVY-WIN11-PUB. The Office Deployment Tool
installed Publisher LTSC 2021 with `windows/publisher.xml`:

```sh
incus copy ivy-win11/base ivy-win11-pub --project ivy -p windows11
```

Start one VM at a time, and first make sure that no other VM of the host
runs, in any project. On 2026-11-17 ivy-win11, ivy-macos and topi-macos ran
at the same time, and the host ran out of memory and stopped. Each Windows
VM takes 12 GiB, and each macOS VM takes 8 GiB.

After that stop, ivy-win11 was restored to its snapshot `base`: the copy of
`topi-win11/clean-with-agent`, renamed, without Office. The snapshot
`office-installed` holds the install of the Office Deployment Tool from
before.

The exports of Office run in the desktop of the user `user`, which Windows
logs on by itself when it starts. The password of `user` does not expire.
On 2026-11-25 it expired after 42 days, and the logon failed with result
1327 in the log Microsoft-Windows-Winlogon/Operational. If the logon fails
again, read that log, and run `net user user` in the VM. The command
`Set-LocalUser -Name user -PasswordNeverExpires $true` keeps the password.

On 2026-12-08 the incus agent of ivy-win11 stopped answering, and
`incus exec` failed with "Failed to connect to the agent". The service
Incus-Agent still ran in Windows. Fast Startup of Windows was on, so a
shutdown hibernated the kernel, and the next start resumed it with the
agent of the session before, whose vsock connection was dead. On
2026-12-09 Fast Startup and hibernation were turned off in the VM:

```powershell
Set-ItemProperty -Path 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Power' -Name HiberbootEnabled -Value 0 -Type DWord
powercfg /hibernate off
```

Each start of the VM now boots Windows fully, and the agent answers about
50 seconds after `incus start`. If the agent does not answer again, log in
over SSH with the key of the host as `user`, read
`(Get-CimInstance Win32_OperatingSystem).LastBootUpTime`, and run
`Restart-Service Incus-Agent -Force`.

A call of `incus exec` can hang when the agent does not answer. So
`ivy-vm.sh` gives each try of `incus exec` 30 seconds while it waits for
the agent, and stops with an error after `AGENT_TIMEOUT` seconds, 600 by
default. Its command `stop` gives the shutdown from inside 60 seconds, and
then waits for the VM to stop or stops it with `incus stop --force`.

On 2026-12-09 the 28 faces of Aptos, from `Microsoft Aptos Fonts.zip` of
download.microsoft.com, went into `C:\Windows\Fonts` of ivy-win11, each
with its value under `HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Fonts`.
Office 2024 draws Aptos and Aptos Narrow with them, as Microsoft 365 does.
The references of the 24 files of the corpus that name Aptos were exported
again. `test/cmd/panose` read the PANOSE numbers of the fonts of the VM
into `internal/font/windowsfonts.go` (D91).

On 2026-12-14 more fonts went into ivy-win11 in the same way, for
`poi/docx/stress004.docx` and `stress011.docx`:

- IRMitra, IRNazanin, IRNazli and IRYakout, 11 faces, from
  github.com/farsi-fonts/IRFonts. The Information Technology Organization
  of Iran released them under the SIL Open Font License in 2022.
- Literata 3.103, 4 faces, from the release of
  github.com/googlefonts/literata, under the SIL Open Font License.
- Traditional Arabic, with the other Arabic supplemental fonts of Windows,
  through `Add-WindowsCapability -Online -Name
  'Language.Fonts.Arab~~~und-ARAB~0.0.1.0'`.

B Lotus of Borna Rayaneh has no source with a clear license, so the VM
does not have it. Word draws it with another font.

The default remote of the incus client of the host can be another host.
`ivy-vm.sh` sets `INCUS_REMOTE=local`, so its commands go to the local
socket.

Apple allows macOS in a VM only on Apple hardware. The maintainers decide
whether to run `ivy-macos` on another host.

## What the maintainer does once

1. Run `ivy-vm.sh start win`. Open the desktop of the Windows VM with
   `incus console ivy-win11 --project ivy --type=vga`.
2. In the desktop, install Office Professional Plus 2024 and Visio
   Professional 2024 in 64 bits, and activate them. `windows/office.xml`
   lists the parts of Office that the exports need.
3. Run `ivy-vm.sh setup win`. It sets Office for the user, so that the
   exports run without a question. It turns off the option of Excel "Scale
   content for A4 or 8.5 x 11" paper sizes" (`A4Letter`), which put each A4
   sheet on US Letter, and makes "Microsoft Print to PDF" the default
   printer of the user. If Office is not installed, it stops.
   `windows/setup.ps1 -Install` installs Office with the Office Deployment
   Tool and `windows/office.xml` instead, but does not activate it.
4. Run `ivy-vm.sh stop win`.
5. Run `ivy-vm.sh start pub`. Open the desktop with `incus console
   ivy-win11-pub --project ivy --type=vga`, and activate Publisher with a
   license of the maintainers. Then run `ivy-vm.sh setup pub`, which sets
   Publisher for the user as step 3 does for Office.
   `windows/setup.ps1 -Install -Config C:\ivy\publisher.xml` installs
   Publisher with the Office Deployment Tool, but does not activate it.
6. Run `ivy-vm.sh stop pub` before you start the Mac VM.
7. Run `ivy-vm.sh setup mac`. If no Apple ID is signed in, it stops and says
   so. Open the desktop with `incus console ivy-macos --project ivy
   --type=vga`, sign in to the App Store, and run the setup again.
8. Run `ivy-vm.sh iwork` once while you watch the desktop of the Mac. macOS
   asks once for each of Pages, Keynote and Numbers whether `ivy-export` can
   control it. Click OK.

## How to make the references

The scripts of the exports are in `../windows/`, next to the review
command. For example:

```sh
test/cmd/review/vm/ivy-vm.sh windows test/cmd/review/windows/office2pdf.ps1 msoffice docx,doc,rtf,xlsx,xls,pptx,ppt -Passwords C:\\ivy\\files\\passwords.tsv
test/cmd/review/vm/ivy-vm.sh windows test/cmd/review/windows/xps2png.ps1 windows/xps xps,oxps
test/cmd/review/vm/ivy-vm.sh windows test/cmd/review/windows/metafile2png.ps1 windows/gdiplus emf,wmf,emz,wmz
test/cmd/review/vm/ivy-vm.sh stop win
VM=pub test/cmd/review/vm/ivy-vm.sh windows test/cmd/review/windows/office2pdf.ps1 msoffice pub
test/cmd/review/vm/ivy-vm.sh stop pub
test/cmd/review/vm/ivy-vm.sh iwork
```

`VM=pub` runs the export on ivy-win11-pub. Its PDF files go into the same
folder of the cache, `msoffice`, as the other files of Office.

PowerPoint, Visio and Publisher also draw each page as a PNG image with
their own renderer (D109). `office2pdf.ps1 -Png` makes these images, and
`ivy-vm.sh` copies them into the folder `msoffice-png` of the cache:

```sh
test/cmd/review/vm/ivy-vm.sh windows test/cmd/review/windows/office2pdf.ps1 msoffice-png pptx,potx,ppsx,pptm,ppsm,ppt,pps,pot,vsdx,vsdm,vstx,vstm,vsd,vst -Png -Passwords C:\\ivy\\files\\passwords.tsv
test/cmd/review/vm/ivy-vm.sh stop win
VM=pub test/cmd/review/vm/ivy-vm.sh windows test/cmd/review/windows/office2pdf.ps1 msoffice-png pub -Png
test/cmd/review/vm/ivy-vm.sh stop pub
```

Before the whole run, export one small kind, such as `vsdx`, and look at
the images. `sources.tsv` of `msoffice-png` records a file as done when the
image of its first page exists.

The Visio files have an export of their own:

```sh
test/cmd/review/vm/ivy-vm.sh windows test/cmd/review/windows/office2pdf.ps1 msoffice vsdx,vsd
```

On 2026-12-09 Visio exported 12 of the 13 Visio files of the corpus, before
it was activated. Visio blocked the drawings of Visio 5 and of Visio 2000 to
2002 until `setup.ps1` turned off their File Block. Visio rejects
`poi/vsd/visio-with-embedded.vsd` with `RPC_E_CALL_REJECTED`, so LibreOffice
is its only reference. Publisher LTSC 2021 exported the 11 pub files on
ivy-win11-pub the same day, also before it was activated.
The export of Publisher uses the intent of a commercial press
(`pbIntentCommercial`), which keeps the page size of a publication. The
intent of printing put each A4 page on the Letter paper of the printer.

On 2026-11-17 Office exported 81 of the 85 files. On 2026-11-19 Excel
exported again the six A4 workbooks that it had put on Letter. Office refuses the other
four, so LibreOffice is their only reference: Word cannot read
`libreoffice/rtf/uxtsorel.rtf` and `poi/docx/deep-table-cell.docx`,
PowerPoint 2024 does not open the PowerPoint 95 file `poi/ppt/ppt95.ppt`,
and PowerPoint fails to open `poi/pptx/a4-slides.pptx`. Pages, Keynote and
Numbers exported all four iWork files of the corpus.

`windows` copies the corpus files with the given extensions into
`C:\ivy\files`, runs the script in the desktop of the user, and copies the
output folder into `test/review/cache/NAME`. `iwork` does the same with
`ivy-macos`, into `test/review/cache/iwork`. Each run writes a TSV of its
results next to the files. The review command reads the PDFs and the PNGs
from the cache. `test/cmd/review/README.md` says how.

The outputs stay in the cache, which git ignores. The review only reads
them, and never starts a VM. `ivy-vm.sh` sends a file to a VM only when its
output is missing or its content changed: `test/review/cache/NAME/sources.tsv`
records the sha256 of each file and whether the export made its output. When
the cache is up to date, the command starts no VM. Set `FORCE=1` to export
every file again, or `RETRY=1` to try again the files that failed.

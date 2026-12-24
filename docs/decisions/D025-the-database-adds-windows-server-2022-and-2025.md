# D25. The database adds Windows Server 2022 and Windows Server 2025

Status: Amends D16.

The database of vlmcsd at the commit of D1 ends at Windows Server 2019.
Windows Server 2022 and Windows Server 2025 send KMS IDs that it does not
hold. kmsd then logs the product as unknown, and refuses the request at the
whitelisting levels 1 and 3. The maintainers asked for kmsd to know both
products, and every other version of Windows or Office that uses KMS. This
is a difference from vlmcsd, so D17 needs this decision. D24 did the same for
Office, and this decision adds to the same file in the same way.

## The new entries

The new entries are three KMS IDs and six SKUs, at the end of each list of
`kmd/kmsd.kmd`, after the entries of D24:

- The KMS ID of Windows Server 2022 is
  `b74263e4-0f92-46c6-bcf8-c11d5efe2959`. Its SKUs are Standard and
  Datacenter.
- The KMS ID of Windows Server 2025 is
  `907f1f65-adcd-4a2e-95bc-4bf500bc6e58`. Its SKUs are Standard, Datacenter
  and Datacenter Azure Edition.
- The KMS ID `cbdcb1ba-e093-4c81-a463-10775291fdf9` is the one that the
  edition `ServerRdsh` sends. Microsoft names that edition Enterprise
  multi-session, and vlmcsd names it Windows 10 Enterprise for Virtual
  Desktops, so the KMS item is named the same with "(Volume)".
- Windows 11 SE, the edition `CloudEdition`, is a new SKU of the KMS ID of
  Windows 10 2015 that vlmcsd holds.

Each KMS item uses the application Windows, the protocol version 6 and the
CSVLK of Windows Server 2019. The minimum count is 5 for a server and 25 for
the multi-session edition, as the license files give.

vlmcsd puts the SKU of Enterprise for Virtual Desktops under the KMS ID of
Windows 10 2015, but the license file of that SKU names
`cbdcb1ba-e093-4c81-a463-10775291fdf9`. kmsd does not change the entry of
vlmcsd, because no index of vlmcsd changes (D24). The server finds a product
by the KMS ID of the request, so a real client of that edition is logged by
the new KMS item.

## Where the IDs come from

Each ID comes from a license file of Microsoft, read the same way as in D24.
A file named `<edition>-Volume-GVLK-<n>-ul-rtm.xrm-ms` holds the SKU ID as
`productSkuId` and the KMS ID in the base64 policy `vl:policy`, at offset 12.
The count at offset 0 is the minimum count.

- The files of Windows Server 2022 and Windows Server 2025 are in the
  evaluation ISOs, builds 20348 and 26100.32230. They are license components
  in `Windows\WinSxS` of `install.wim`, compressed in the DCS format. The
  LZMS decompressor of wimlib expands them.
- The files of Windows 11 SE and of the multi-session edition are in
  `C:\Windows\System32\spp\tokens\skus` of Windows 11 Pro, build 26300.

## What is left out

The license of the KMS host of Windows Server 2025, in the folder
`csvlk-pack`, lists two more KMS IDs that the database does not hold:
`e85ee727-69c4-4528-99d2-216b0f065e38` and
`3b576817-7b75-4362-9e13-223f2d9e9c97`. The license of the KMS host of
Windows Server 2022 does not list them. They are most likely the KMS IDs of
the LTSC editions of 2024. The evaluation ISO of Windows 11 Enterprise LTSC
2024 holds only the licenses of the evaluation, and no file at hand names
the product that sends either ID. kmsd does not add an entry with a name
that it cannot show, so a client that sends one of them is still logged as
unknown and still gets the Windows ePID.

Microsoft no longer gives an evaluation ISO of Windows 10 Enterprise LTSC
2021, so its license files were not read.

## The CSVLK

The new KMS IDs use the CSVLK of Windows Server 2019, as every Windows entry
of vlmcsd does. The license files of the KMS host of Windows Server 2025 hold
its own CSVLK, with the group 4919 and its ranges of key IDs. kmsd does not
add that CSVLK now. It also needs a default ePID and a host build of 26100,
and a client does not check the group of an ePID.

## The oracle

The recordings `v6-ws2022` and `v6-ws2025` show that vlmcsd, with
`kmsd.kmd`, gives the same answer as kmsd to the new products.

## The real client

A VM installed with the Desktop Experience from the evaluation ISO of Windows
Server 2025 changed to the edition ServerStandard with the public volume key
of Microsoft. It activated against a build of kmsd with the new database, and
kmsd logged the product as Windows Server 2025. The Server Core images of the
same ISO cannot change their edition, because they do not hold the license
text of the target edition.

# D24. The database adds Office 2021 and Office 2024

Status: Amends D16.

The database of vlmcsd at the commit of D1 ends at Office 2019. Office LTSC
2021 and Office LTSC 2024 send KMS IDs that it does not hold. kmsd then logs
the product as unknown, answers with the ePID of the Windows CSVLK, and
refuses the request at the whitelisting levels 1 and 3. The maintainers asked
for kmsd to know both products. This is a difference from vlmcsd, so D17
needs this decision.

## What kmsd embeds

kmsd embeds `kmd/kmsd.kmd` in place of `kmd/vlmcsd.kmd`. The new file holds
every entry of `vlmcsd.kmd` in the same order, then the new entries at the
end of each list. No index of an entry of vlmcsd changes, so a request for a
product of vlmcsd gets the same answer as before.

`vlmcsd.kmd` stays in the repository as the copy of `etc/vlmcsd.kmd` of the
upstream source, and nothing changes it. `kmd.Encode` writes a database in
the format that `kmd.Parse` reads. `TestTheEmbeddedDatabaseIsCurrent` builds
`kmsd.kmd` from `vlmcsd.kmd` and a table of the new entries, and fails when
the file is not current. With `-update`, the test writes the file.

## The new entries

The new entries are two KMS IDs and 28 SKUs:

- The KMS ID of Office 2021 is `86d50b16-4808-41af-b83b-b338274318b2`. It
  has 13 SKUs, and also the three SKUs of the preview of Office 2024.
- The KMS ID of Office 2024 is `a8973cb5-bf03-0a4c-9cef-703099645ab3`. It
  has 12 SKUs, because Office 2024 has no Publisher.
- Each entry uses the application `Office2013+`, the protocol version 6 and
  the minimum count of 5, the same as Office 2019.

The IDs come from the license files of Office in
`C:\Program Files\Microsoft Office\root\Licenses16` of an Office LTSC 2024
installation of version 16.0.17932. Each file named
`<product>VL_KMS_Client_AE-ul.xrm-ms` holds the SKU ID as `productSkuId`. It
holds the KMS ID in the base64 policy `vl:policy`, as a GUID in the byte order
of Windows at offset 12. The same method gives the KMS ID of Office 2019 that
vlmcsd holds, so the method reads the right field.

## The CSVLK

The new KMS IDs use the CSVLK of Office 2019, so a client gets an Office ePID.
kmsd does not add a CSVLK for Office 2021 or Office 2024. A CSVLK needs the
group ID and the range of key IDs of the host key, and the files of an Office
client do not hold them. kmsd adds such a CSVLK only from a source that does.

## The oracle

The C oracle gives `-j kmd/kmsd.kmd` to vlmcsd and to vlmcs, so that the C
programs and kmsd use the same database. vlmcs needs it to find a new
product with `-l`. vlmcsd reads a database of any size, because it uses the
counts in the header. A recording in which vlmcs sends nothing now fails the
test, because a wrong `-l` once wrote an empty recording. The recordings `v6-office2021` and `v6-office2024` show
that vlmcsd and kmsd give the same answer to the new products.

## The real client

Office LTSC Professional Plus 2024 activated against kmsd before this change,
with the Windows ePID. After the change, the same client activated against a
build with `kmsd.kmd`, and kmsd logged the product as Office 2024.

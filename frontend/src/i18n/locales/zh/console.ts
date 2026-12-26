import invoice from './invoice'
import adminAccessKeys from './adminAccessKeys'
import mcp from './mcp'
import dashboard from './dashboard'
import channelMonitorV2 from './channelMonitorV2'
import batchImage from './batchImage'
import admin from './admin'
import misc from './misc'
import rewards from './rewards'
import usdt from './usdt'
import operations from './operations'
import planOps from './planOps'
import tickets from './tickets'
import teams from './teams'
import cluster from './cluster'

export default {
  invoice,
  ...planOps,
  ...cluster,
  adminAccessKeys,
  mcp,
  ...dashboard,
  ...channelMonitorV2,
  ...batchImage,
  admin,
  ...misc,
  rewards,
  operations,
  usdt,
  tickets,
  teams,
}
